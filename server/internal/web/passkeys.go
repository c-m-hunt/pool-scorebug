package web

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/c-m-hunt/pool-scorebug/server/internal/auth"
	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
)

const maxPasskeys = 10

// ceremonies holds challenges between "begin" and "finish". They live in
// memory: the app runs as one replica, and a restart only costs a retry.
type ceremonies struct {
	mu    sync.Mutex
	open  map[string]ceremony
	order []string
}

type ceremony struct {
	session webauthn.SessionData
	userID  string
	name    string
	expires time.Time
}

const (
	ceremonyLife  = 5 * time.Minute
	maxCeremonies = 10_000
)

func newCeremonies() *ceremonies { return &ceremonies{open: map[string]ceremony{}} }

func (c *ceremonies) begin(v ceremony) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	// Oldest first, so this stops at the first one worth keeping. When full,
	// the oldest goes: that is better than refusing everybody.
	for len(c.order) > 0 {
		old, live := c.open[c.order[0]]
		if live && now.Before(old.expires) && len(c.order) < maxCeremonies {
			break
		}
		delete(c.open, c.order[0])
		c.order = c.order[1:]
	}
	id := auth.NewToken()
	v.expires = now.Add(ceremonyLife)
	c.open[id] = v
	c.order = append(c.order, id)
	return id
}

// take removes the ceremony, so that each challenge is answered only once.
func (c *ceremonies) take(id string) (ceremony, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, found := c.open[id]
	delete(c.open, id)
	return v, found && time.Now().Before(v.expires)
}

// passkeyUser adapts an account to the interface of the WebAuthn library.
type passkeyUser struct {
	store.User
	credentials []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte                         { return []byte(u.ID) }
func (u passkeyUser) WebAuthnName() string                       { return u.Email }
func (u passkeyUser) WebAuthnDisplayName() string                { return u.Name }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func (s *Server) passkeyUser(r *http.Request, u store.User) (passkeyUser, error) {
	keys, err := s.store.Passkeys(r.Context(), u.ID)
	if err != nil {
		return passkeyUser{}, err
	}
	pu := passkeyUser{User: u}
	for _, k := range keys {
		var c webauthn.Credential
		if err := json.Unmarshal(k.Credential, &c); err != nil {
			return pu, err
		}
		pu.credentials = append(pu.credentials, c)
	}
	return pu, nil
}

func (s *Server) listPasskeys(w http.ResponseWriter, r *http.Request, u store.User) error {
	keys, err := s.store.Passkeys(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return ok(w, keys)
}

func (s *Server) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Name, Password string }
	if err := readJSON(r, &in); err != nil {
		return err
	}
	name := strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 60 {
		return problem(http.StatusUnprocessableEntity, "Enter a name for the passkey")
	}
	if err := s.confirmPassword(w, r, u, in.Password); err != nil {
		return err
	}
	pu, err := s.passkeyUser(r, u)
	if err != nil {
		return err
	}
	if len(pu.credentials) >= maxPasskeys {
		return problem(http.StatusUnprocessableEntity, "Remove an old passkey first")
	}
	options, session, err := s.webauthn.BeginRegistration(pu,
		webauthn.WithExclusions(webauthn.Credentials(pu.credentials).CredentialDescriptors()))
	if err != nil {
		return err
	}
	flow := s.ceremonies.begin(ceremony{session: *session, userID: u.ID, name: name})
	return ok(w, map[string]any{"flow": flow, "options": options.Response})
}

func (s *Server) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, found := s.ceremonies.take(r.URL.Query().Get("flow"))
	if !found || c.userID != u.ID {
		return problem(http.StatusBadRequest, "That took too long. Try again")
	}
	pu, err := s.passkeyUser(r, u)
	if err != nil {
		return err
	}
	credential, err := s.webauthn.FinishRegistration(pu, c.session, r)
	if err != nil {
		slog.Warn("passkey registration failed", "user", u.ID, "error", err)
		return problem(http.StatusBadRequest, "The passkey was not accepted")
	}
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	if err := s.store.AddPasskey(r.Context(), u.ID, store.Passkey{
		ID: credentialID(credential.ID), Name: c.name, CreatedAt: time.Now().UnixMilli(), Credential: data,
	}); err != nil {
		return err
	}
	slog.Info("passkey added", "user", u.ID)
	return done(w)
}

func (s *Server) deletePasskey(w http.ResponseWriter, r *http.Request, u store.User) error {
	if err := s.store.DeletePasskey(r.Context(), u.ID, r.PathValue("id")); err != nil {
		return err
	}
	slog.Info("passkey removed", "user", u.ID)
	return done(w)
}

func credentialID(id []byte) string { return base64.RawURLEncoding.EncodeToString(id) }

// passkeyLoginBegin does not ask who is signing in: the passkey says so. That
// also means it cannot be used to find out which accounts exist.
func (s *Server) passkeyLoginBegin(w http.ResponseWriter, _ *http.Request) error {
	options, session, err := s.webauthn.BeginDiscoverableLogin()
	if err != nil {
		return err
	}
	flow := s.ceremonies.begin(ceremony{session: *session})
	return ok(w, map[string]any{"flow": flow, "options": options.Response})
}

func (s *Server) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) error {
	c, found := s.ceremonies.take(r.URL.Query().Get("flow"))
	if !found || c.userID != "" {
		return problem(http.StatusBadRequest, "That took too long. Try again")
	}
	lookup := func(_, handle []byte) (webauthn.User, error) {
		u, err := s.store.UserByID(r.Context(), string(handle))
		if err != nil {
			return nil, err
		}
		return s.passkeyUser(r, u)
	}
	wu, credential, err := s.webauthn.FinishPasskeyLogin(lookup, c.session, r)
	if err != nil {
		slog.Warn("passkey sign-in failed", "error", err)
		return problem(http.StatusUnauthorized, "The passkey was not accepted")
	}
	u := wu.(passkeyUser)
	if credential.Authenticator.CloneWarning {
		slog.Warn("passkey counter went backwards", "user", u.ID)
		return problem(http.StatusUnauthorized, "The passkey was not accepted. Use your password")
	}
	// Store the new signature counter for the next clone check.
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	if err := s.store.UpdatePasskey(r.Context(), credentialID(credential.ID), data); err != nil {
		return err
	}
	return s.startSession(w, r, u.User, "passkey")
}
