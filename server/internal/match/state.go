// Package match holds the rules of a pool match: the state that is stored, the
// operations that change it, and the derived view that is sent to clients. It
// has no I/O, so all of it can be tested directly.
package match

import "crypto/rand"

type Side string

const (
	Home Side = "home"
	Away Side = "away"
)

func (s Side) valid() bool { return s == Home || s == Away }

func (s Side) other() Side {
	if s == Home {
		return Away
	}
	return Home
}

const (
	FormatTeam    = "team"
	FormatSingles = "singles"
)

// Layers are the overlays that the Program output can show or hide. Each one
// is also available as its own browser source.
var Layers = []string{
	"scorebug", "corner", "scoreboard", "sidebar", "versus", "result",
	"race", "clock", "lowerthird", "ticker", "holding",
}

var Themes = []string{"pulse", "chalk", "baize"}

type Team struct {
	Name   string `json:"name"`
	Short  string `json:"short"`
	Colour string `json:"colour"`
}

type Score struct {
	Home int `json:"home"`
	Away int `json:"away"`
}

// Game is one pairing of players. Frames records who won each frame in order;
// the score is always derived from it, so the two can never disagree.
type Game struct {
	ID        string `json:"id"`
	Home      string `json:"home"`
	Away      string `json:"away"`
	Frames    []Side `json:"frames"`
	Breaker   Side   `json:"breaker"`
	HomeBalls string `json:"homeBalls"`
}

type Caption struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
}

// Clock is the shot clock. While it runs, EndsAt (Unix ms) is the truth;
// while it is stopped, RemainingMs is.
type Clock struct {
	Seconds     int   `json:"seconds"`
	Running     bool  `json:"running"`
	EndsAt      int64 `json:"endsAt"`
	RemainingMs int64 `json:"remainingMs"`
}

// State is what is stored for a board.
type State struct {
	Format         string          `json:"format"`
	Title          string          `json:"title"`
	Subtitle       string          `json:"subtitle"`
	RaceTo         int             `json:"raceTo"`
	AutoScore      bool            `json:"autoScore"`
	AlternateBreak bool            `json:"alternateBreak"`
	Home           Team            `json:"home"`
	Away           Team            `json:"away"`
	ManualScore    Score           `json:"manualScore"`
	Games          []Game          `json:"games"`
	LiveID         string          `json:"liveId"`
	Show           map[string]bool `json:"show"`
	LowerThird     Caption         `json:"lowerThird"`
	Holding        Caption         `json:"holding"`
	CountdownTo    int64           `json:"countdownTo"`
	Ticker         string          `json:"ticker"`
	Clock          Clock           `json:"clock"`
	Theme          string          `json:"theme"`
}

func New() State {
	g := newGame("", "")
	return State{
		Format:         FormatTeam,
		RaceTo:         5,
		AutoScore:      true,
		AlternateBreak: true,
		Home:           Team{Name: "Home", Short: "HOM", Colour: "#ef4848"},
		Away:           Team{Name: "Away", Short: "AWY", Colour: "#4f8ef7"},
		Games:          []Game{g},
		LiveID:         g.ID,
		Show:           map[string]bool{"scorebug": true},
		Holding:        Caption{Title: "Starting soon"},
		Clock:          Clock{Seconds: 30, RemainingMs: 30_000},
		Theme:          "pulse",
	}
}

func newGame(home, away string) Game {
	return Game{ID: rand.Text(), Home: home, Away: away, Frames: []Side{}}
}

func (g Game) score() Score {
	var s Score
	for _, f := range g.Frames {
		if f == Home {
			s.Home++
		} else {
			s.Away++
		}
	}
	return s
}

func (g Game) winner(raceTo int) Side {
	s := g.score()
	switch {
	case s.Home >= raceTo:
		return Home
	case s.Away >= raceTo:
		return Away
	}
	return ""
}

// GameView is a game with everything derived that a client would otherwise
// have to work out for itself.
type GameView struct {
	Game
	Score  Score `json:"score"`
	Winner Side  `json:"winner"`
	Live   bool  `json:"live"`
	// Breaking is who breaks in the current frame. Breaker, on the embedded
	// game, is who broke first.
	Breaking Side `json:"breaking"`
	// Decider is true while the next frame wins the game for either player.
	Decider bool `json:"decider"`
}

// View is the only shape that leaves the server.
type View struct {
	Format         string          `json:"format"`
	Title          string          `json:"title"`
	Subtitle       string          `json:"subtitle"`
	RaceTo         int             `json:"raceTo"`
	AutoScore      bool            `json:"autoScore"`
	AlternateBreak bool            `json:"alternateBreak"`
	Home           Team            `json:"home"`
	Away           Team            `json:"away"`
	Score          Score           `json:"score"`
	Games          []GameView      `json:"games"`
	Complete       bool            `json:"complete"`
	Show           map[string]bool `json:"show"`
	LowerThird     Caption         `json:"lowerThird"`
	Holding        Caption         `json:"holding"`
	CountdownTo    int64           `json:"countdownTo"`
	Ticker         string          `json:"ticker"`
	Clock          Clock           `json:"clock"`
	Theme          string          `json:"theme"`
}

func (s State) View() View {
	games := s.Games
	liveID := s.LiveID
	// A singles match is its first game. Others are kept, unseen, so that a
	// mistaken format change does not lose a team sheet.
	if s.Format == FormatSingles && len(games) > 0 {
		games = games[:1]
		liveID = games[0].ID
	}

	v := View{
		Format: s.Format, Title: s.Title, Subtitle: s.Subtitle, RaceTo: s.RaceTo,
		AutoScore: s.AutoScore, AlternateBreak: s.AlternateBreak,
		Home: s.Home, Away: s.Away,
		Games: make([]GameView, 0, len(games)), Complete: len(games) > 0,
		Show: s.Show, LowerThird: s.LowerThird, Holding: s.Holding,
		CountdownTo: s.CountdownTo, Ticker: s.Ticker, Clock: s.Clock, Theme: s.Theme,
	}
	if v.Show == nil {
		v.Show = map[string]bool{}
	}

	var won Score
	for _, g := range games {
		gv := GameView{Game: g, Score: g.score(), Winner: g.winner(s.RaceTo), Live: g.ID == liveID, Breaking: g.Breaker}
		if s.AlternateBreak && g.Breaker != "" && len(g.Frames)%2 == 1 {
			gv.Breaking = g.Breaker.other()
		}
		gv.Decider = s.RaceTo > 1 && gv.Score == Score{s.RaceTo - 1, s.RaceTo - 1}
		switch gv.Winner {
		case Home:
			won.Home++
		case Away:
			won.Away++
		default:
			v.Complete = false
		}
		v.Games = append(v.Games, gv)
	}

	switch {
	case s.Format == FormatSingles && len(v.Games) > 0:
		v.Score = v.Games[0].Score
	case s.AutoScore:
		v.Score = won
	default:
		v.Score = s.ManualScore
	}
	return v
}

// Started reports whether there is a result worth keeping.
func (s State) Started() bool {
	for _, g := range s.Games {
		if len(g.Frames) > 0 {
			return true
		}
	}
	return s.ManualScore != Score{}
}
