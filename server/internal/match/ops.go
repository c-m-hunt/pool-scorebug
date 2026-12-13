package match

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxGames  = 40
	maxRaceTo = 50
	maxName   = 60
	maxTitle  = 80
	maxTicker = 400
)

// Invalid is an error caused by the request, safe to show to the user.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// Op is one change to a board. Clients send the change rather than a whole new
// state, so two people scoring the same match cannot overwrite each other.
type Op struct {
	Type string `json:"type"`

	GameID string `json:"gameId,omitempty"`
	Side   Side   `json:"side,omitempty"`
	Delta  int    `json:"delta,omitempty"`

	Match *MatchFields `json:"match,omitempty"`
	Game  *GameFields  `json:"game,omitempty"`

	Layer string `json:"layer,omitempty"`
	On    bool   `json:"on,omitempty"`

	Caption *Caption `json:"caption,omitempty"`
	Text    string   `json:"text,omitempty"`
	Seconds int      `json:"seconds,omitempty"`
	Action  string   `json:"action,omitempty"`
}

type MatchFields struct {
	Format         string `json:"format"`
	Title          string `json:"title"`
	Subtitle       string `json:"subtitle"`
	RaceTo         int    `json:"raceTo"`
	AutoScore      bool   `json:"autoScore"`
	AlternateBreak bool   `json:"alternateBreak"`
	Home           Team   `json:"home"`
	Away           Team   `json:"away"`
}

type GameFields struct {
	Home      string `json:"home"`
	Away      string `json:"away"`
	Breaker   Side   `json:"breaker"`
	HomeBalls string `json:"homeBalls"`
}

var colourPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// clean trims, flattens control characters and enforces a length.
func clean(field, s string, limit int) (string, error) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	if utf8.RuneCountInString(s) > limit {
		return "", Invalid(fmt.Sprintf("%s must be %d characters or fewer", field, limit))
	}
	return s, nil
}

func cleanAll(limit int, fields map[string]*string) error {
	for name, p := range fields {
		v, err := clean(name, *p, limit)
		if err != nil {
			return err
		}
		*p = v
	}
	return nil
}

// Apply returns the state after op. The input is never modified.
func Apply(s State, op Op, now time.Time) (State, error) {
	s.Games = slices.Clone(s.Games)
	s.Show = maps.Clone(s.Show)
	if s.Show == nil {
		s.Show = map[string]bool{}
	}

	switch op.Type {
	case "match":
		return applyMatch(s, op)

	case "addGame":
		if len(s.Games) >= maxGames {
			return s, Invalid(fmt.Sprintf("A match can have at most %d games", maxGames))
		}
		g := newGame("", "")
		if op.Game != nil {
			if err := setGame(&g, *op.Game); err != nil {
				return s, err
			}
		}
		s.Games = append(s.Games, g)
		if s.LiveID == "" {
			s.LiveID = g.ID
		}

	case "updateGame":
		i, err := s.find(op.GameID)
		if err != nil {
			return s, err
		}
		if op.Game == nil {
			return s, Invalid("Game details are missing")
		}
		if err := setGame(&s.Games[i], *op.Game); err != nil {
			return s, err
		}

	case "removeGame":
		i, err := s.find(op.GameID)
		if err != nil {
			return s, err
		}
		if len(s.Games) == 1 {
			return s, Invalid("A match needs at least one game")
		}
		s.Games = slices.Delete(s.Games, i, i+1)
		if s.LiveID == op.GameID {
			s.LiveID = ""
		}

	case "moveGame":
		i, err := s.find(op.GameID)
		if err != nil {
			return s, err
		}
		if j := i + op.Delta; (op.Delta == 1 || op.Delta == -1) && j >= 0 && j < len(s.Games) {
			s.Games[i], s.Games[j] = s.Games[j], s.Games[i]
		}

	case "live":
		if op.GameID != "" {
			if _, err := s.find(op.GameID); err != nil {
				return s, err
			}
		}
		s.LiveID = op.GameID

	case "frame":
		return applyFrame(s, op)

	case "teamScore":
		if !op.Side.valid() || (op.Delta != 1 && op.Delta != -1) {
			return s, Invalid("Unknown score change")
		}
		if s.AutoScore {
			return s, Invalid("The team score is automatic. Turn that off to change it by hand")
		}
		p := &s.ManualScore.Home
		if op.Side == Away {
			p = &s.ManualScore.Away
		}
		*p = min(max(*p+op.Delta, 0), 99)

	case "show":
		if !slices.Contains(Layers, op.Layer) {
			return s, Invalid("Unknown overlay")
		}
		if op.On {
			s.Show[op.Layer] = true
		} else {
			delete(s.Show, op.Layer)
		}

	case "lowerThird", "holding":
		if op.Caption == nil {
			return s, Invalid("Text is missing")
		}
		c := *op.Caption
		if err := cleanAll(maxTitle, map[string]*string{"Title": &c.Title, "Subtitle": &c.Subtitle}); err != nil {
			return s, err
		}
		if op.Type == "lowerThird" {
			s.LowerThird = c
		} else {
			s.Holding = c
		}

	case "ticker":
		t, err := clean("Ticker", op.Text, maxTicker)
		if err != nil {
			return s, err
		}
		s.Ticker = t

	case "countdown":
		if op.Seconds < 0 || op.Seconds > 6*60*60 {
			return s, Invalid("The countdown must be 6 hours or less")
		}
		s.CountdownTo = 0
		if op.Seconds > 0 {
			s.CountdownTo = now.Add(time.Duration(op.Seconds) * time.Second).UnixMilli()
		}

	case "clock":
		return applyClock(s, op, now)

	case "theme":
		if !slices.Contains(Themes, op.Text) {
			return s, Invalid("Unknown theme")
		}
		s.Theme = op.Text

	case "newMatch":
		return applyNewMatch(s, op)

	default:
		return s, Invalid("Unknown operation")
	}
	return s, nil
}

func (s State) find(id string) (int, error) {
	i := slices.IndexFunc(s.Games, func(g Game) bool { return g.ID == id })
	if i < 0 {
		return 0, Invalid("That game no longer exists")
	}
	return i, nil
}

func applyMatch(s State, op Op) (State, error) {
	if op.Match == nil {
		return s, Invalid("Match details are missing")
	}
	m := *op.Match
	if m.Format != FormatTeam && m.Format != FormatSingles {
		return s, Invalid("Unknown match format")
	}
	if m.RaceTo < 1 || m.RaceTo > maxRaceTo {
		return s, Invalid(fmt.Sprintf("Race to must be from 1 to %d", maxRaceTo))
	}
	if err := cleanAll(maxTitle, map[string]*string{"Title": &m.Title, "Subtitle": &m.Subtitle}); err != nil {
		return s, err
	}
	if err := cleanAll(maxName, map[string]*string{"Home team": &m.Home.Name, "Away team": &m.Away.Name}); err != nil {
		return s, err
	}
	if err := cleanAll(4, map[string]*string{"Home short name": &m.Home.Short, "Away short name": &m.Away.Short}); err != nil {
		return s, err
	}
	if !colourPattern.MatchString(m.Home.Colour) || !colourPattern.MatchString(m.Away.Colour) {
		return s, Invalid("Team colours must look like #1a2b3c")
	}

	// Start a hand-kept score from the current automatic one, not from zero.
	if s.AutoScore && !m.AutoScore && s.Format == FormatTeam {
		s.ManualScore = s.View().Score
	}

	s.Format, s.Title, s.Subtitle, s.RaceTo = m.Format, m.Title, m.Subtitle, m.RaceTo
	s.AutoScore, s.AlternateBreak = m.AutoScore, m.AlternateBreak
	s.Home, s.Away = m.Home, m.Away
	return s, nil
}

func setGame(g *Game, f GameFields) error {
	if err := cleanAll(maxName, map[string]*string{"Home player": &f.Home, "Away player": &f.Away}); err != nil {
		return err
	}
	if f.Breaker != "" && !f.Breaker.valid() {
		return Invalid("Unknown side")
	}
	if f.HomeBalls != "" && f.HomeBalls != "red" && f.HomeBalls != "yellow" {
		return Invalid("Balls must be red or yellow")
	}
	g.Home, g.Away, g.Breaker, g.HomeBalls = f.Home, f.Away, f.Breaker, f.HomeBalls
	return nil
}

func applyFrame(s State, op Op) (State, error) {
	i, err := s.find(op.GameID)
	if err != nil {
		return s, err
	}
	if !op.Side.valid() {
		return s, Invalid("Unknown side")
	}
	g := &s.Games[i]
	g.Frames = slices.Clone(g.Frames)
	switch op.Delta {
	case 1:
		if g.winner(s.RaceTo) != "" {
			return s, Invalid("This game is already won")
		}
		g.Frames = append(g.Frames, op.Side)
		// Ball colours belong to a frame, so the next one starts open.
		g.HomeBalls = ""
	case -1:
		for j := len(g.Frames) - 1; j >= 0; j-- {
			if g.Frames[j] == op.Side {
				g.Frames = slices.Delete(g.Frames, j, j+1)
				break
			}
		}
	default:
		return s, Invalid("Unknown score change")
	}
	return s, nil
}

func applyClock(s State, op Op, now time.Time) (State, error) {
	c := &s.Clock
	if op.Seconds != 0 {
		if op.Seconds < 5 || op.Seconds > 600 {
			return s, Invalid("The shot clock must be from 5 to 600 seconds")
		}
		c.Seconds = op.Seconds
	}
	full := int64(c.Seconds) * 1000
	remaining := c.RemainingMs
	if c.Running {
		remaining = max(c.EndsAt-now.UnixMilli(), 0)
	}

	switch op.Action {
	case "start":
		if remaining == 0 {
			remaining = full
		}
		c.Running = true
	case "restart":
		c.Running, remaining = true, full
	case "stop":
		c.Running = false
	case "reset":
		c.Running, remaining = false, full
	case "extend":
		remaining = min(remaining+full, 600_000)
	default:
		return s, Invalid("Unknown clock action")
	}

	c.RemainingMs, c.EndsAt = remaining, 0
	if c.Running {
		c.EndsAt = now.UnixMilli() + remaining
	}
	return s, nil
}

// applyNewMatch clears the scores. Action "keep" also keeps the team sheet, for
// a rematch; otherwise the names go too. Branding and settings always stay.
func applyNewMatch(s State, op Op) (State, error) {
	if op.Action == "keep" {
		for i := range s.Games {
			s.Games[i].Frames = []Side{}
			s.Games[i].HomeBalls = ""
		}
	} else {
		fresh := New()
		s.Games = fresh.Games
		s.Home, s.Away = fresh.Home, fresh.Away
		s.Subtitle = ""
	}
	s.LiveID = s.Games[0].ID
	s.ManualScore = Score{}
	s.CountdownTo = 0
	s.Clock.Running, s.Clock.EndsAt, s.Clock.RemainingMs = false, 0, int64(s.Clock.Seconds)*1000
	s.Show = map[string]bool{"scorebug": true}
	return s, nil
}
