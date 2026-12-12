package web

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c-m-hunt/pool-scorebug/server/internal/auth"
	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
)

// startSession sets the cookie. Strict is right for this app: no other site has
// a reason to link into a signed-in page and expect it to work first time.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User, method string) error {
	if u.Disabled {
		slog.Warn("sign-in refused: account disabled", "user", u.ID)
		return problem(http.StatusForbidden, "This account is disabled")
	}
	token, err := s.store.CreateSession(r.Context(), u.ID, time.Now())
	if err != nil {
		return err
	}
	s.setCookie(w, token, 30*24*60*60)
	slog.Info("signed in", "user", u.ID, "method", method)
	return ok(w, u)
}

func (s *Server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.publicURL.Scheme == "https", SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) sessionToken(r *http.Request) string {
	if c, err := r.Cookie(s.cookieName); err == nil {
		return c.Value
	}
	return ""
}

// checkPassword is the only way to check a password, so that every place that
// asks for one is throttled.
func (s *Server) checkPassword(w http.ResponseWriter, r *http.Request, email, hash, password string) error {
	if wait := s.throttle.Attempt(email, time.Now()); wait > 0 {
		seconds := int(math.Ceil(wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		return problem(http.StatusTooManyRequests, fmt.Sprintf("Too many attempts. Wait %d seconds, or use a passkey", seconds))
	}
	// No real password is this long, and hashing it would be wasted work.
	good := false
	if len(password) <= 1024 {
		var err error
		if good, err = auth.CheckPassword(r.Context(), hash, password); err != nil {
			return err
		}
	}
	if !good {
		slog.Warn("wrong password", "known_account", hash != "")
		return problem(http.StatusUnauthorized, "The email or password is wrong")
	}
	s.throttle.Succeeded(email)
	return nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Email, Password string }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	u, err := s.store.UserByEmail(r.Context(), in.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err := s.checkPassword(w, r, store.NormaliseEmail(in.Email), u.PasswordHash, in.Password); err != nil {
		return err
	}
	return s.startSession(w, r, u, "password")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, u store.User) error {
	if err := s.store.DeleteSession(r.Context(), s.sessionToken(r)); err != nil {
		return err
	}
	s.hub.closeUser(u.ID)
	s.setCookie(w, "", -1)
	return done(w)
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, u store.User) error { return ok(w, u) }

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Current, Password string }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if err := s.confirmPassword(w, r, u, in.Current); err != nil {
		return err
	}
	if p := auth.PasswordProblem(in.Password, u.Email); p != "" {
		return problem(http.StatusUnprocessableEntity, p)
	}
	hash, err := auth.HashPassword(r.Context(), in.Password)
	if err != nil {
		return err
	}
	if err := s.store.SetPassword(r.Context(), u.ID, hash, s.sessionToken(r)); err != nil {
		return err
	}
	// Live connections were authorised by sessions that may now be gone. The
	// page that is still signed in reconnects by itself.
	s.hub.closeUser(u.ID)
	slog.Info("password changed", "user", u.ID)
	return done(w)
}

// confirmPassword asks a signed-in user for their password again. A stolen
// session alone must not be enough to take over the account. It is a 403, not
// a 401, because the client treats a 401 as "signed out".
func (s *Server) confirmPassword(w http.ResponseWriter, r *http.Request, u store.User, password string) error {
	err := s.checkPassword(w, r, u.Email, u.PasswordHash, password)
	var he httpError
	if errors.As(err, &he) && he.status == http.StatusUnauthorized {
		return problem(http.StatusForbidden, "Your current password is wrong")
	}
	return err
}

// ---- Invites -------------------------------------------------------------

func badInvite(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return problem(http.StatusNotFound, "This link has expired or was already used. Ask for a new one")
	}
	return err
}

func (s *Server) checkInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Token string }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	i, err := s.store.InviteByToken(r.Context(), in.Token, time.Now())
	if err != nil {
		return badInvite(err)
	}
	return ok(w, map[string]any{"email": i.Email, "reset": i.Reset})
}

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Token, Name, Password string }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	// Check the token before the expensive hash, so that only a person with a
	// real link can make the server do that work.
	i, err := s.store.InviteByToken(r.Context(), in.Token, time.Now())
	if err != nil {
		return badInvite(err)
	}
	name := strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(name); !i.Reset && (n == 0 || n > 60) {
		return problem(http.StatusUnprocessableEntity, "Enter a name of 60 characters or fewer")
	}
	if p := auth.PasswordProblem(in.Password, i.Email); p != "" {
		return problem(http.StatusUnprocessableEntity, p)
	}
	hash, err := auth.HashPassword(r.Context(), in.Password)
	if err != nil {
		return err
	}
	u, err := s.store.UseInvite(r.Context(), in.Token, name, hash, time.Now())
	if err != nil {
		return badInvite(err)
	}
	s.hub.closeUser(u.ID)
	s.throttle.Succeeded(u.Email)
	slog.Info("invite used", "user", u.ID, "reset", i.Reset)
	return s.startSession(w, r, u, "invite")
}

// InviteURL keeps the token in the fragment, which browsers do not send, so it
// stays out of access logs.
func InviteURL(publicURL *url.URL, token string) string {
	return publicURL.String() + "/join#" + token
}

// ---- Administration ------------------------------------------------------

func ValidEmail(email string) bool {
	a, err := mail.ParseAddress(email)
	return err == nil && a.Address == email && len(email) <= 254
}

func (s *Server) adminUsers(w http.ResponseWriter, r *http.Request, _ store.User) error {
	users, err := s.store.Users(r.Context())
	if err != nil {
		return err
	}
	invites, err := s.store.Invites(r.Context(), time.Now())
	if err != nil {
		return err
	}
	return ok(w, map[string]any{"users": users, "invites": invites})
}

func (s *Server) adminInvite(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Email string
		Admin bool
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	email := store.NormaliseEmail(in.Email)
	if !ValidEmail(email) {
		return problem(http.StatusUnprocessableEntity, "Enter a valid email address")
	}
	token, err := s.store.CreateInvite(r.Context(), email, in.Admin, time.Now())
	if errors.Is(err, store.ErrExists) {
		return problem(http.StatusConflict, "That person already has an account")
	}
	if err != nil {
		return err
	}
	slog.Info("invite created", "by", u.ID, "admin", in.Admin)
	return ok(w, map[string]string{"url": InviteURL(s.publicURL, token)})
}

func (s *Server) adminDeleteInvite(w http.ResponseWriter, r *http.Request, _ store.User) error {
	if err := s.store.DeleteInvite(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) adminReset(w http.ResponseWriter, r *http.Request, u store.User) error {
	target, err := s.store.UserByID(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	token, err := s.store.CreateReset(r.Context(), target, time.Now())
	if err != nil {
		return err
	}
	slog.Info("password reset link created", "by", u.ID, "user", target.ID)
	return ok(w, map[string]string{"url": InviteURL(s.publicURL, token)})
}

func (s *Server) adminSetDisabled(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Disabled bool }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	id := r.PathValue("id")
	if id == u.ID {
		return problem(http.StatusUnprocessableEntity, "You cannot disable your own account")
	}
	if err := s.store.SetDisabled(r.Context(), id, in.Disabled); err != nil {
		return err
	}
	s.hub.closeUser(id)
	// Their overlays stop as well. A shared board is closed for its other
	// scorers too, but they reconnect by themselves.
	boards, err := s.store.Boards(r.Context(), id)
	if err != nil {
		return err
	}
	for _, b := range boards {
		s.hub.closeBoard(b.ID)
	}
	slog.Info("account changed", "by", u.ID, "user", id, "disabled", in.Disabled)
	return done(w)
}
