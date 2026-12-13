package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c-m-hunt/pool-scorebug/server/internal/match"
	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
)

const maxBoards = 25

type boardSummary struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Owned     bool       `json:"owned"`
	OwnerName string     `json:"ownerName"`
	UpdatedAt int64      `json:"updatedAt"`
	View      match.View `json:"view"`
}

func summary(b store.Board, u store.User) boardSummary {
	return boardSummary{b.ID, b.Name, b.OwnerID == u.ID, b.OwnerName, b.UpdatedAt, b.State.View()}
}

func boardName(r *http.Request) (string, error) {
	var in struct{ Name string }
	if err := readJSON(r, &in); err != nil {
		return "", err
	}
	name := strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 60 {
		return "", problem(http.StatusUnprocessableEntity, "Enter a name of 60 characters or fewer")
	}
	return name, nil
}

func (s *Server) listBoards(w http.ResponseWriter, r *http.Request, u store.User) error {
	boards, err := s.store.Boards(r.Context(), u.ID)
	if err != nil {
		return err
	}
	out := make([]boardSummary, 0, len(boards))
	for _, b := range boards {
		out = append(out, summary(b, u))
	}
	return ok(w, out)
}

func (s *Server) createBoard(w http.ResponseWriter, r *http.Request, u store.User) error {
	name, err := boardName(r)
	if err != nil {
		return err
	}
	id, err := s.store.CreateBoard(r.Context(), u.ID, name, maxBoards, time.Now())
	if errors.Is(err, store.ErrExists) {
		return problem(http.StatusUnprocessableEntity, "You have the maximum number of boards. Delete one first")
	}
	if err != nil {
		return err
	}
	return ok(w, map[string]string{"id": id})
}

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request, u store.User) error {
	b, err := s.store.Board(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	out := struct {
		boardSummary
		OverlayURL string         `json:"overlayUrl"`
		Scorers    []store.Scorer `json:"scorers"`
	}{boardSummary: summary(b, u), OverlayURL: s.publicURL.String() + "/o/" + b.OverlayToken, Scorers: []store.Scorer{}}
	if out.Owned {
		if out.Scorers, err = s.store.Scorers(r.Context(), b.ID); err != nil {
			return err
		}
	}
	return ok(w, out)
}

func (s *Server) applyOp(w http.ResponseWriter, r *http.Request, u store.User) error {
	var op match.Op
	if err := readJSON(r, &op); err != nil {
		return err
	}
	b, err := s.store.UpdateBoard(r.Context(), u.ID, r.PathValue("id"), op, time.Now())
	if err != nil {
		return err
	}
	msg := stateMessage(b)
	s.hub.publish(b.ID, msg)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, err = w.Write(msg)
	return err
}

func (s *Server) results(w http.ResponseWriter, r *http.Request, u store.User) error {
	results, err := s.store.Results(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	return ok(w, results)
}

func (s *Server) renameBoard(w http.ResponseWriter, r *http.Request, u store.User) error {
	name, err := boardName(r)
	if err != nil {
		return err
	}
	if err := s.store.RenameBoard(r.Context(), u.ID, r.PathValue("id"), name); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) deleteBoard(w http.ResponseWriter, r *http.Request, u store.User) error {
	id := r.PathValue("id")
	if err := s.store.DeleteBoard(r.Context(), u.ID, id); err != nil {
		return err
	}
	s.hub.closeBoard(id)
	return done(w)
}

func (s *Server) rotateToken(w http.ResponseWriter, r *http.Request, u store.User) error {
	id := r.PathValue("id")
	if err := s.store.RotateOverlayToken(r.Context(), u.ID, id); err != nil {
		return err
	}
	// Overlays on the old link are cut off now, not at their next reconnect.
	s.hub.closeBoard(id)
	slog.Info("overlay link replaced", "user", u.ID, "board", id)
	return done(w)
}

func (s *Server) addScorer(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Email string }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	err := s.store.AddScorer(r.Context(), u.ID, r.PathValue("id"), in.Email)
	if errors.Is(err, store.ErrNotFound) {
		return problem(http.StatusUnprocessableEntity, "No other account uses that email. Ask an administrator to invite them")
	}
	if err != nil {
		return err
	}
	return done(w)
}

func (s *Server) removeScorer(w http.ResponseWriter, r *http.Request, u store.User) error {
	id := r.PathValue("id")
	if err := s.store.RemoveScorer(r.Context(), u.ID, id, r.PathValue("user")); err != nil {
		return err
	}
	s.hub.closeBoard(id)
	return done(w)
}
