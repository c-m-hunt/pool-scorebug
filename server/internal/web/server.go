// Package web is the HTTP and WebSocket interface.
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/c-m-hunt/pool-scorebug/server/internal/auth"
	"github.com/c-m-hunt/pool-scorebug/server/internal/match"
	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
)

const maxBody = 64 << 10

type Server struct {
	store      *store.Store
	hub        *hub
	throttle   *auth.Throttle
	webauthn   *webauthn.WebAuthn
	ceremonies *ceremonies
	publicURL  *url.URL
	cookieName string
	staticDir  string
}

// ParsePublicURL refuses plain HTTP anywhere except the local machine, because
// the session cookie would cross the network unencrypted.
func ParsePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	local := u.Hostname() == "localhost" // Not 127.0.0.1: passkeys need a name.
	if u.Host == "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && !(u.Scheme == "http" && local)) {
		return nil, fmt.Errorf("PUBLIC_URL %q must be an https:// origin (http:// is allowed for localhost only)", raw)
	}
	u.Path = ""
	return u, nil
}

func New(st *store.Store, publicURL *url.URL, staticDir string) (*Server, error) {
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          publicURL.Hostname(),
		RPDisplayName: "Pool Scorebug",
		RPOrigins:     []string{publicURL.String()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, err
	}
	s := &Server{
		store: st, hub: newHub(), throttle: auth.NewThrottle(), webauthn: wa,
		ceremonies: newCeremonies(), publicURL: publicURL, staticDir: staticDir,
		// __Host- makes the browser insist on Secure, Path=/ and this exact host.
		cookieName: "__Host-session",
	}
	if publicURL.Scheme == "http" {
		s.cookieName = "session"
	}
	return s, nil
}

// Close ends all live connections, which a graceful HTTP shutdown does not.
func (s *Server) Close() { s.hub.closeAll() }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, h handler) { mux.Handle(pattern, s.serve(h)) }
	user := func(pattern string, h userHandler) { handle(pattern, s.withUser(h)) }
	admin := func(pattern string, h userHandler) {
		user(pattern, func(w http.ResponseWriter, r *http.Request, u store.User) error {
			if !u.Admin {
				return problem(http.StatusForbidden, "Only an administrator can do that")
			}
			return h(w, r, u)
		})
	}

	// Open to everybody. Each one is its own gate.
	handle("POST /api/login", s.login)
	handle("POST /api/passkey/login/begin", s.passkeyLoginBegin)
	handle("POST /api/passkey/login/finish", s.passkeyLoginFinish)
	handle("POST /api/invite/check", s.checkInvite)
	handle("POST /api/invite/accept", s.acceptInvite)
	handle("GET /api/overlay/{token}/live", s.overlayLive)

	user("GET /api/me", s.me)
	user("POST /api/logout", s.logout)
	user("POST /api/me/password", s.changePassword)
	user("GET /api/me/passkeys", s.listPasskeys)
	user("POST /api/me/passkeys/begin", s.passkeyRegisterBegin)
	user("POST /api/me/passkeys/finish", s.passkeyRegisterFinish)
	user("DELETE /api/me/passkeys/{id}", s.deletePasskey)

	user("GET /api/boards", s.listBoards)
	user("POST /api/boards", s.createBoard)
	user("GET /api/boards/{id}", s.getBoard)
	user("PATCH /api/boards/{id}", s.renameBoard)
	user("DELETE /api/boards/{id}", s.deleteBoard)
	user("POST /api/boards/{id}/ops", s.applyOp)
	user("GET /api/boards/{id}/live", s.boardLive)
	user("GET /api/boards/{id}/results", s.results)
	user("POST /api/boards/{id}/overlay-token", s.rotateToken)
	user("POST /api/boards/{id}/scorers", s.addScorer)
	user("DELETE /api/boards/{id}/scorers/{user}", s.removeScorer)

	admin("GET /api/admin/users", s.adminUsers)
	admin("POST /api/admin/invites", s.adminInvite)
	admin("DELETE /api/admin/invites/{id}", s.adminDeleteInvite)
	admin("POST /api/admin/users/{id}/reset", s.adminReset)
	admin("POST /api/admin/users/{id}/disabled", s.adminSetDisabled)

	handle("/api/", func(http.ResponseWriter, *http.Request) error {
		return problem(http.StatusNotFound, "Not found")
	})

	s.static(mux)

	app := secureHeaders(s.publicURL, s.requireHost(http.NewCrossOriginProtection().Handler(mux)))

	// Probes come from the kubelet with the pod address as the host name, so
	// they stay outside the host check.
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	root.Handle("/", app)
	return root
}

// ---- Security middleware -------------------------------------------------

func (s *Server) requireHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Host, s.publicURL.Host) {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// secureHeaders applies to every response. Scripts, styles and fonts come only
// from this origin, with nothing inline.
func secureHeaders(publicURL *url.URL, next http.Handler) http.Handler {
	ws := "ws" + strings.TrimPrefix(publicURL.Scheme, "http") + "://" + publicURL.Host
	csp := func(connect, ancestors string) string {
		return "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; " +
			"connect-src 'self' " + ws + connect + "; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors " + ancestors
	}
	overlay := csp("", "'self'")
	// The OBS setup connects to the OBS on the person's own computer.
	control := csp(" ws://127.0.0.1:*", "'none'")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// The control page shows overlays in a frame. Nothing else is framed.
		if strings.HasPrefix(r.URL.Path, "/o/") {
			h.Set("Content-Security-Policy", overlay)
		} else {
			h.Set("Content-Security-Policy", control)
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		if publicURL.Scheme == "https" {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// ---- Handler plumbing ----------------------------------------------------

type handler func(http.ResponseWriter, *http.Request) error
type userHandler func(http.ResponseWriter, *http.Request, store.User) error

// httpError is an error whose message is meant for the user.
type httpError struct {
	status  int
	message string
}

func (e httpError) Error() string { return e.message }

func problem(status int, message string) error { return httpError{status, message} }

// serve runs a handler and turns its error into a response. Anything that was
// not written for the user is logged and replaced with a plain message.
func (s *Server) serve(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		err := h(w, r)
		if err == nil {
			return
		}
		status, message := http.StatusInternalServerError, "Something went wrong. Try again"
		var he httpError
		var invalid match.Invalid
		switch {
		case errors.As(err, &he):
			status, message = he.status, he.message
		case errors.As(err, &invalid):
			status, message = http.StatusUnprocessableEntity, invalid.Error()
		case errors.Is(err, store.ErrNotFound):
			status, message = http.StatusNotFound, "Not found"
		case errors.Is(err, auth.ErrBusy):
			status, message = http.StatusServiceUnavailable, "The server is busy. Try again in a few seconds"
		default:
			// The pattern, not the path: paths can contain overlay tokens.
			slog.Error("request failed", "route", r.Pattern, "error", err)
		}
		writeJSON(w, status, map[string]string{"error": message})
	})
}

func (s *Server) withUser(h userHandler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		cookie, err := r.Cookie(s.cookieName)
		if err != nil {
			return problem(http.StatusUnauthorized, "Sign in first")
		}
		u, err := s.store.UserBySession(r.Context(), cookie.Value, time.Now())
		if errors.Is(err, store.ErrNotFound) {
			return problem(http.StatusUnauthorized, "Sign in first")
		}
		if err != nil {
			return err
		}
		return h(w, r, u)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, v any) error { return writeJSON(w, http.StatusOK, v) }

func done(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func readJSON(r *http.Request, v any) error {
	if mt, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); mt != "application/json" {
		return problem(http.StatusUnsupportedMediaType, "Send JSON")
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return problem(http.StatusBadRequest, "The request is not valid")
	}
	return nil
}

// ---- Static files --------------------------------------------------------

// static serves the built client. Only known pages return HTML, so a scanner
// that asks for /.env or /wp-login.php gets a 404 and not the app.
func (s *Server) static(mux *http.ServeMux) {
	page := func(name string) http.HandlerFunc {
		file := filepath.Join(s.staticDir, name)
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, file)
		}
	}
	app := page("app.html")
	for _, p := range []string{"/{$}", "/login", "/join", "/account", "/users", "/b/{id}"} {
		mux.HandleFunc("GET "+p, app)
	}
	mux.HandleFunc("GET /o/{token}/{layer}", page("overlay.html"))

	for _, name := range []string{"favicon.svg", "robots.txt"} {
		mux.HandleFunc("GET /"+name, page(name))
	}
	assets := http.FileServer(filesOnly{http.Dir(filepath.Join(s.staticDir, "assets"))})
	mux.Handle("GET /assets/", http.StripPrefix("/assets", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Names contain a hash of the content, so they never change.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		assets.ServeHTTP(w, r)
	})))
}

// filesOnly hides directory listings.
type filesOnly struct{ http.FileSystem }

func (f filesOnly) Open(name string) (http.File, error) {
	file, err := f.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	if info, err := file.Stat(); err != nil || info.IsDir() {
		file.Close()
		return nil, os.ErrNotExist
	}
	return file, nil
}
