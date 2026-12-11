package tests

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

// presenceAt builds a tracker reading a clock the test drives, so claims can
// be aged out without sleeping through the real TTL.
func presenceAt(now *time.Time) *service.Presence {
	return service.NewPresence(func() time.Time { return *now })
}

// record applies one report and fails the test if it is refused.
func record(t *testing.T, presence *service.Presence, email string, report service.PresenceReport) {
	t.Helper()
	if err := presence.Record(caller(email), report); err != nil {
		t.Fatalf("Record(%q, %+v) = %v", email, report, err)
	}
}

func TestAClaimHoldsUntilItExpires(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})

	if !presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a fresh claim should mark the user as watching")
	}

	now = now.Add(push.PresenceTTL - time.Second)
	if !presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a claim inside the TTL should still hold")
	}

	now = now.Add(2 * time.Second)
	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a claim past the TTL should be ignored")
	}
}

func TestAClaimIsScopedToTheChatAndUser(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})

	if presence.IsWatching("dev@example.com", "chat-2") {
		t.Fatal("watching one chat must not silence another")
	}
	if presence.IsWatching("other@example.com", "chat-1") {
		t.Fatal("one user's claim must not silence another user")
	}
	if presence.IsWatching("", "chat-1") || presence.IsWatching("dev@example.com", "  ") {
		t.Fatal("a blank user or chat is never watched")
	}
}

// The subscription store keys on a lowercased email, so a claim made under a
// differently-cased address has to resolve to the same user or the filter
// silently stops matching.
func TestClaimsIgnoreEmailCaseAndSurroundingSpace(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "  Dev@Example.COM ", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})

	if !presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("presence should key on the same normalized email push does")
	}
}

func TestReleaseWithdrawsAClaimImmediately(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", Revision: 2})

	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a released claim should not survive its TTL")
	}
}

// A background tab signing off must not cancel the focused tab's claim,
// whichever order the two requests land in.
func TestClientsClaimIndependently(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "focused", ChatID: "chat-1", Revision: 1})
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "background", Revision: 1})

	if !presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("one client going away should leave another client's claim standing")
	}
}

// A caller that sends no client id is still tracked, as a single implicit
// client, rather than silently failing to register a claim.
func TestAMissingClientIDStillClaims(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "dev@example.com", service.PresenceReport{ChatID: "chat-1", Revision: 1})

	if !presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("an absent client id should fall back to one implicit client")
	}

	record(t, presence, "dev@example.com", service.PresenceReport{Revision: 2})
	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("that implicit client should be releasable the same way")
	}
}

// An oversized client id is cut down, so two ids that agree on their first
// MaxPresenceClientIDLength bytes are the same client.
func TestAnOversizedClientIDIsCutDown(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	prefix := fmt.Sprintf("%0*d", push.MaxPresenceClientIDLength, 0)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: prefix + "-first", ChatID: "chat-1", Revision: 1})
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: prefix + "-second", Revision: 2})

	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("client ids were not cut to the same key")
	}
}

func TestFilterRemovesOnlyWatchers(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "watcher@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})
	record(t, presence, "elsewhere@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-2", Revision: 1})

	kept := presence.Filter(
		[]string{"watcher@example.com", "elsewhere@example.com", "away@example.com"},
		"chat-1",
	)

	want := []string{"elsewhere@example.com", "away@example.com"}
	if len(kept) != len(want) {
		t.Fatalf("kept %v, want %v", kept, want)
	}
	for i, email := range want {
		if kept[i] != email {
			t.Fatalf("kept %v, want %v", kept, want)
		}
	}
	if got := presence.Filter([]string{"watcher@example.com"}, " "); len(got) != 1 {
		t.Fatalf("a blank chat filtered %v", got)
	}
}

// A deployment that never wired presence up must notify exactly as before.
func TestNilPresenceFiltersNothing(t *testing.T) {
	var presence *service.Presence
	recipients := []string{"dev@example.com"}

	if got := presence.Filter(recipients, "chat-1"); len(got) != 1 {
		t.Fatalf("nil presence should keep every recipient, got %v", got)
	}
	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("nil presence should never report a watcher")
	}
	// Neither entry point may panic on a tracker that was never built.
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", Revision: 2})
}

// Once a user has MaxPresenceClientsPerUser clients, a new one retires the
// client whose last report is oldest instead of growing the set.
func TestStaleClientsAreEvictedRatherThanAccumulating(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "oldest", ChatID: "chat-1", Revision: 1})
	for i := 1; i < push.MaxPresenceClientsPerUser; i++ {
		now = now.Add(time.Second)
		record(t, presence, "dev@example.com", service.PresenceReport{ClientID: fmt.Sprintf("tab-%d", i), ChatID: "chat-2", Revision: 1})
	}
	if !presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a client within the cap was evicted")
	}

	now = now.Add(time.Second)
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "one-too-many", ChatID: "chat-2", Revision: 1})
	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("the oldest client survived a report past the cap")
	}
	if !presence.IsWatching("dev@example.com", "chat-2") {
		t.Fatal("eviction dropped the newer clients")
	}
}

func TestDelayedClaimCannotOverrideANewerRelease(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)

	// The release reaches the server first; the earlier claim arrives late.
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", Revision: 2})
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 1})

	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a delayed claim revived a client after its newer release")
	}
}

func TestNewestPresenceRevisionWinsAcrossChatChanges(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)

	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-2", Revision: 3})
	record(t, presence, "dev@example.com", service.PresenceReport{ClientID: "tab-1", ChatID: "chat-1", Revision: 2})

	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("an older claim replaced the current chat")
	}
	if !presence.IsWatching("dev@example.com", "chat-2") {
		t.Fatal("the newest claim was not retained")
	}
}

// A report without a revision cannot be ordered, and one without an identity
// belongs to nobody; both are refused rather than silently dropped.
func TestARecordNeedsARevisionAndAnIdentity(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	presence := presenceAt(&now)

	if err := presence.Record(caller("dev@example.com"), service.PresenceReport{ChatID: "chat-1"}); !errors.Is(err, push.ErrPresenceRevisionRequired) {
		t.Fatalf("err = %v, want ErrPresenceRevisionRequired", err)
	}
	var missing *service.Presence
	if err := missing.Record(caller("dev@example.com"), service.PresenceReport{ChatID: "chat-1"}); !errors.Is(err, push.ErrPresenceRevisionRequired) {
		t.Fatalf("nil tracker err = %v, want ErrPresenceRevisionRequired", err)
	}
	if err := presence.Record(caller("  "), service.PresenceReport{ChatID: "chat-1", Revision: 1}); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("err = %v, want ErrInvalidIdentity", err)
	}
	if presence.IsWatching("dev@example.com", "chat-1") {
		t.Fatal("a refused report was recorded")
	}
}
