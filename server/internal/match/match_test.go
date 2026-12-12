package match

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.UnixMilli(1_000_000)

func must(t *testing.T, s State, ops ...Op) State {
	t.Helper()
	for _, op := range ops {
		var err error
		if s, err = Apply(s, op, now); err != nil {
			t.Fatalf("%+v: %v", op, err)
		}
	}
	return s
}

func refuse(t *testing.T, s State, op Op) {
	t.Helper()
	var invalid Invalid
	if _, err := Apply(s, op, now); !errors.As(err, &invalid) {
		t.Fatalf("%+v: want Invalid, got %v", op, err)
	}
}

func fields(s State) *MatchFields {
	return &MatchFields{
		Format: s.Format, Title: s.Title, Subtitle: s.Subtitle, RaceTo: s.RaceTo,
		AutoScore: s.AutoScore, AlternateBreak: s.AlternateBreak, Home: s.Home, Away: s.Away,
	}
}

func frame(id string, side Side, delta int) Op {
	return Op{Type: "frame", GameID: id, Side: side, Delta: delta}
}

func TestRaceIsWonAndCountsForTheTeam(t *testing.T) {
	s := New()
	m := fields(s)
	m.RaceTo = 2
	id := s.Games[0].ID
	s = must(t, s, Op{Type: "match", Match: m}, frame(id, Away, 1), frame(id, Home, 1), frame(id, Away, 1))

	v := s.View()
	if v.Games[0].Winner != Away || v.Score != (Score{0, 1}) || !v.Complete {
		t.Fatalf("unexpected view %+v", v)
	}
	refuse(t, s, frame(id, Home, 1))

	s = must(t, s, frame(id, Away, -1))
	if v = s.View(); v.Complete || v.Score != (Score{}) || v.Games[0].Score != (Score{1, 1}) {
		t.Fatalf("undo did not reopen the game: %+v", v)
	}
}

func TestRemovingAFrameThatWasNotWonIsHarmless(t *testing.T) {
	s := New()
	s = must(t, s, frame(s.Games[0].ID, Home, -1))
	if s.View().Games[0].Score != (Score{}) {
		t.Fatal("score went negative")
	}
}

func TestBreakAlternates(t *testing.T) {
	s := New()
	id := s.Games[0].ID
	s = must(t, s, Op{Type: "updateGame", GameID: id, Game: &GameFields{Breaker: Home, HomeBalls: "red"}}, frame(id, Home, 1))
	g := s.View().Games[0]
	if g.Breaking != Away {
		t.Fatalf("breaking = %q", g.Breaking)
	}
	if g.HomeBalls != "" {
		t.Fatal("ball colours carried over to the next frame")
	}
}

func TestApplyDoesNotChangeItsInput(t *testing.T) {
	s := New()
	id := s.Games[0].ID
	must(t, s, frame(id, Home, 1), Op{Type: "show", Layer: "ticker", On: true})
	if len(s.Games[0].Frames) != 0 || s.Show["ticker"] {
		t.Fatal("input state was modified")
	}
}

func TestManualScoreStartsFromAutomatic(t *testing.T) {
	s := New()
	m := fields(s)
	m.RaceTo = 1
	s = must(t, s, Op{Type: "match", Match: m}, frame(s.Games[0].ID, Home, 1))
	refuse(t, s, Op{Type: "teamScore", Side: Home, Delta: 1})
	m.AutoScore = false
	s = must(t, s, Op{Type: "match", Match: m}, Op{Type: "teamScore", Side: Home, Delta: 1})
	if got := s.View().Score; got != (Score{2, 0}) {
		t.Fatalf("score = %+v", got)
	}
}

func TestSinglesUsesTheFirstGameAndKeepsTheRest(t *testing.T) {
	s := must(t, New(), Op{Type: "addGame"})
	m := fields(s)
	m.Format = FormatSingles
	s = must(t, s, Op{Type: "match", Match: m}, Op{Type: "live", GameID: s.Games[1].ID}, frame(s.Games[0].ID, Home, 1))
	v := s.View()
	if len(v.Games) != 1 || !v.Games[0].Live || v.Score != (Score{1, 0}) || len(s.Games) != 2 {
		t.Fatalf("unexpected view %+v", v)
	}
}

func TestClock(t *testing.T) {
	s := must(t, New(), Op{Type: "clock", Action: "restart", Seconds: 30})
	if s.Clock.EndsAt != now.UnixMilli()+30_000 {
		t.Fatalf("clock = %+v", s.Clock)
	}
	s, _ = Apply(s, Op{Type: "clock", Action: "stop"}, now.Add(10*time.Second))
	if s.Clock.Running || s.Clock.RemainingMs != 20_000 {
		t.Fatalf("clock = %+v", s.Clock)
	}
	s, _ = Apply(s, Op{Type: "clock", Action: "extend"}, now)
	if s.Clock.RemainingMs != 50_000 {
		t.Fatalf("clock = %+v", s.Clock)
	}
}

func TestBadInputIsRefused(t *testing.T) {
	s := New()
	long := strings.Repeat("x", 500)
	badColour, badRace, badFormat := fields(s), fields(s), fields(s)
	badColour.Home.Colour = "red;background:url(x)"
	badRace.RaceTo = 0
	badFormat.Format = "x"
	for _, op := range []Op{
		{Type: "nope"},
		{Type: "match"},
		{Type: "match", Match: badColour},
		{Type: "match", Match: badRace},
		{Type: "match", Match: badFormat},
		{Type: "ticker", Text: long},
		{Type: "show", Layer: "nope", On: true},
		{Type: "theme", Text: "nope"},
		{Type: "live", GameID: "nope"},
		{Type: "removeGame", GameID: s.Games[0].ID},
		{Type: "clock", Action: "start", Seconds: 1},
		{Type: "countdown", Seconds: -1},
		frame(s.Games[0].ID, "x", 1),
		frame(s.Games[0].ID, Home, 5),
	} {
		refuse(t, s, op)
	}
}

func TestNewMatch(t *testing.T) {
	s := New()
	id := s.Games[0].ID
	s = must(t, s, Op{Type: "updateGame", GameID: id, Game: &GameFields{Home: "Ann", Away: "Bob"}}, frame(id, Home, 1))
	if !s.Started() {
		t.Fatal("want started")
	}
	kept := must(t, s, Op{Type: "newMatch", Action: "keep"})
	if kept.Started() || kept.Games[0].Home != "Ann" {
		t.Fatalf("rematch = %+v", kept)
	}
	cleared := must(t, s, Op{Type: "newMatch"})
	if cleared.Started() || cleared.Games[0].Home != "" {
		t.Fatalf("new match = %+v", cleared)
	}
}

func TestDeciderIsTheLastPossibleFrame(t *testing.T) {
	s := New()
	m := fields(s)
	m.RaceTo = 2
	id := s.Games[0].ID
	s = must(t, s, Op{Type: "match", Match: m}, frame(id, Home, 1))
	if s.View().Games[0].Decider {
		t.Fatal("1-0 in a race to 2 is not a decider")
	}
	s = must(t, s, frame(id, Away, 1))
	if !s.View().Games[0].Decider {
		t.Fatal("1-1 in a race to 2 is a decider")
	}
	s = must(t, s, frame(id, Home, 1))
	if s.View().Games[0].Decider {
		t.Fatal("a game that is won has no decider")
	}
}
