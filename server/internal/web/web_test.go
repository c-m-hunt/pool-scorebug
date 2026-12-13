package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
)

const password = "correct horse battery"

type env struct {
	t     *testing.T
	store *store.Store
	url   string
}

func setup(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	static := t.TempDir()
	os.Mkdir(filepath.Join(static, "assets"), 0o755)
	for _, f := range []string{"app.html", "overlay.html", "assets/a.js"} {
		os.WriteFile(filepath.Join(static, f), []byte(f), 0o644)
	}
	ts := httptest.NewUnstartedServer(nil)
	_, port, _ := net.SplitHostPort(ts.Listener.Addr().String())
	u, err := ParsePublicURL("http://localhost:" + port)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(st, u, static)
	if err != nil {
		t.Fatal(err)
	}
	ts.Config.Handler = srv.Handler()
	ts.Start()
	t.Cleanup(func() { srv.Close(); ts.Close(); st.Close() })
	return &env{t, st, u.String()}
}

type client struct {
	*env
	http *http.Client
}

func (e *env) anonymous() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e, &http.Client{Jar: jar}}
}

// join makes an account through the real invite flow.
func (e *env) join(email string, admin bool) *client {
	e.t.Helper()
	token, err := e.store.CreateInvite(e.t.Context(), email, admin, time.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	c := e.anonymous()
	c.want(200, "POST", "/api/invite/accept", map[string]any{"token": token, "name": email, "password": password}, nil)
	return c
}

func (c *client) do(method, path string, body any, headers ...string) (int, []byte) {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, c.url+path, r)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (c *client) want(status int, method, path string, body, out any) {
	c.t.Helper()
	got, b := c.do(method, path, body)
	if got != status {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, got, status, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatal(err)
		}
	}
}

type board struct {
	ID         string
	OverlayURL string
	Scorers    []struct{ ID string }
	View       struct{ Games []struct{ ID string } }
}

func (c *client) board() board {
	c.t.Helper()
	var b board
	c.want(200, "POST", "/api/boards", map[string]string{"name": "Table 1"}, &b)
	c.want(200, "GET", "/api/boards/"+b.ID, nil, &b)
	return b
}

type message struct {
	Rev  int64
	View struct{ Score struct{ Home, Away int } }
}

func (c *client) dial(path string) *websocket.Conn {
	c.t.Helper()
	conn, _, err := websocket.Dial(c.t.Context(), c.url+path, &websocket.DialOptions{HTTPClient: c.http})
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func read(t *testing.T, conn *websocket.Conn) (message, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, b, err := conn.Read(ctx)
	var m message
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	return m, err
}

func overlayPath(b board) string {
	u, _ := url.Parse(b.OverlayURL)
	return "/api/overlay/" + strings.TrimPrefix(u.Path, "/o/") + "/live"
}

func TestEverythingPrivateNeedsASession(t *testing.T) {
	c := setup(t).anonymous()
	for _, route := range []string{
		"GET /api/me", "POST /api/logout", "POST /api/me/password", "GET /api/me/passkeys",
		"POST /api/me/passkeys/begin", "POST /api/me/passkeys/finish", "DELETE /api/me/passkeys/x",
		"GET /api/boards", "POST /api/boards", "GET /api/boards/x", "PATCH /api/boards/x", "DELETE /api/boards/x",
		"POST /api/boards/x/ops", "GET /api/boards/x/live", "GET /api/boards/x/results", "POST /api/boards/x/overlay-token",
		"POST /api/boards/x/scorers", "DELETE /api/boards/x/scorers/y",
		"GET /api/admin/users", "POST /api/admin/invites", "DELETE /api/admin/invites/x",
		"POST /api/admin/users/x/reset", "POST /api/admin/users/x/disabled",
	} {
		method, path, _ := strings.Cut(route, " ")
		c.want(401, method, path, map[string]any{}, nil)
	}
}

func TestOrdinaryUserIsNotAnAdministrator(t *testing.T) {
	e := setup(t)
	admin, user := e.join("admin@example.com", true), e.join("user@example.com", false)
	user.want(403, "GET", "/api/admin/users", nil, nil)
	user.want(403, "POST", "/api/admin/invites", map[string]any{"email": "x@example.com", "admin": true}, nil)
	admin.want(200, "GET", "/api/admin/users", nil, nil)
}

func TestBoardsArePrivateToTheirOwner(t *testing.T) {
	e := setup(t)
	owner, other := e.join("owner@example.com", false), e.join("other@example.com", true)
	b := owner.board()
	path := "/api/boards/" + b.ID
	op := map[string]any{"type": "frame", "gameId": b.View.Games[0].ID, "side": "home", "delta": 1}

	other.want(404, "GET", path, nil, nil)
	other.want(404, "POST", path+"/ops", op, nil)
	other.want(404, "PATCH", path, map[string]string{"name": "mine"}, nil)
	other.want(404, "DELETE", path, nil, nil)
	other.want(404, "POST", path+"/overlay-token", map[string]any{}, nil)
	conn := other.dial(path + "/live")
	if _, err := read(t, conn); websocket.CloseStatus(err) != statusGone {
		t.Fatalf("socket on another user's board: %v", err)
	}

	// A scorer can score, and nothing more.
	owner.want(204, "POST", path+"/scorers", map[string]string{"email": "Other@Example.com"}, nil)
	other.want(200, "POST", path+"/ops", op, nil)
	other.want(404, "DELETE", path, nil, nil)
	other.want(404, "POST", path+"/overlay-token", map[string]any{}, nil)
	other.want(422, "POST", path+"/scorers", map[string]string{"email": "owner@example.com"}, nil)

	owner.want(200, "GET", path, nil, &b)
	owner.want(204, "DELETE", path+"/scorers/"+b.Scorers[0].ID, nil, nil)
	other.want(404, "POST", path+"/ops", op, nil)
}

func TestOverlayFollowsTheScoreUntilItsLinkIsReplaced(t *testing.T) {
	e := setup(t)
	owner := e.join("owner@example.com", false)
	b := owner.board()
	conn := e.anonymous().dial(overlayPath(b))
	first, err := read(t, conn)
	if err != nil {
		t.Fatal(err)
	}

	// One game to one frame, so that a frame changes the team score.
	owner.want(200, "POST", "/api/boards/"+b.ID+"/ops", map[string]any{"type": "match", "match": map[string]any{
		"format": "singles", "raceTo": 3, "home": map[string]string{"colour": "#000000"}, "away": map[string]string{"colour": "#000000"},
	}}, nil)
	owner.want(200, "POST", "/api/boards/"+b.ID+"/ops", map[string]any{"type": "frame", "gameId": b.View.Games[0].ID, "side": "home", "delta": 1}, nil)
	var m message
	for m.Rev < first.Rev+2 {
		if m, err = read(t, conn); err != nil {
			t.Fatal(err)
		}
	}
	if m.View.Score.Home != 1 {
		t.Fatalf("overlay score = %+v", m.View.Score)
	}

	owner.want(204, "POST", "/api/boards/"+b.ID+"/overlay-token", map[string]any{}, nil)
	if _, err := read(t, conn); err == nil {
		t.Fatal("old overlay link still connected")
	}
	if _, err := read(t, e.anonymous().dial(overlayPath(b))); websocket.CloseStatus(err) != statusGone {
		t.Fatalf("old overlay link: %v", err)
	}
}

func TestSocketRefusesAnotherOrigin(t *testing.T) {
	e := setup(t)
	owner := e.join("owner@example.com", false)
	b := owner.board()
	_, res, err := websocket.Dial(t.Context(), e.url+"/api/boards/"+b.ID+"/live", &websocket.DialOptions{
		HTTPClient: owner.http, HTTPHeader: http.Header{"Origin": {"https://evil.example"}},
	})
	if err == nil || res.StatusCode != 403 {
		t.Fatalf("cross-origin socket: %v", err)
	}
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	e := setup(t)
	owner := e.join("owner@example.com", false)
	body := map[string]string{"name": "x"}
	if code, _ := owner.do("POST", "/api/boards", body, "Sec-Fetch-Site", "cross-site"); code != 403 {
		t.Errorf("cross-site = %d", code)
	}
	if code, _ := owner.do("POST", "/api/boards", body, "Origin", "https://evil.example"); code != 403 {
		t.Errorf("other origin = %d", code)
	}
	if code, _ := owner.do("POST", "/api/boards", body, "Content-Type", "text/plain"); code != 415 {
		t.Errorf("text/plain = %d", code)
	}
}

func TestInviteWorksOnce(t *testing.T) {
	e := setup(t)
	token, _ := e.store.CreateInvite(t.Context(), "a@example.com", false, time.Now())
	accept := map[string]any{"token": token, "name": "A", "password": password}
	e.anonymous().want(422, "POST", "/api/invite/accept", map[string]any{"token": token, "name": "A", "password": "short"}, nil)
	e.anonymous().want(200, "POST", "/api/invite/accept", accept, nil)
	e.anonymous().want(404, "POST", "/api/invite/accept", accept, nil)

	old, _ := e.store.CreateInvite(t.Context(), "b@example.com", false, time.Now().Add(-8*24*time.Hour))
	e.anonymous().want(404, "POST", "/api/invite/check", map[string]string{"token": old}, nil)
}

func TestLoginThrottlesKnownAndUnknownAccountsAlike(t *testing.T) {
	e := setup(t)
	e.join("a@example.com", false)
	for _, email := range []string{"a@example.com", "nobody@example.com"} {
		c := e.anonymous()
		var codes []int
		for range 6 {
			code, _ := c.do("POST", "/api/login", map[string]string{"email": email, "password": "wrong"})
			codes = append(codes, code)
		}
		if fmt.Sprint(codes) != "[401 401 401 401 401 429]" {
			t.Errorf("%s: %v", email, codes)
		}
	}
}

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	e := setup(t)
	first := e.join("a@example.com", false)
	second := e.anonymous()
	second.want(200, "POST", "/api/login", map[string]string{"email": "A@example.com ", "password": password}, nil)

	change := map[string]string{"current": "wrong password!", "password": "a different passphrase"}
	first.want(403, "POST", "/api/me/password", change, nil)
	change["current"] = password
	first.want(204, "POST", "/api/me/password", change, nil)
	first.want(200, "GET", "/api/me", nil, nil)
	second.want(401, "GET", "/api/me", nil, nil)
}

func TestDisablingAnAccountTakesEffectAtOnce(t *testing.T) {
	e := setup(t)
	admin, user := e.join("admin@example.com", true), e.join("user@example.com", false)
	b := user.board()
	overlay, control := e.anonymous().dial(overlayPath(b)), user.dial("/api/boards/"+b.ID+"/live")
	read(t, overlay)
	read(t, control)

	var me struct{ ID string }
	user.want(200, "GET", "/api/me", nil, &me)
	admin.want(204, "POST", "/api/admin/users/"+me.ID+"/disabled", map[string]bool{"disabled": true}, nil)

	user.want(401, "GET", "/api/me", nil, nil)
	user.want(403, "POST", "/api/login", map[string]string{"email": "user@example.com", "password": password}, nil)
	for name, conn := range map[string]*websocket.Conn{"overlay": overlay, "control": control} {
		if _, err := read(t, conn); err == nil || t.Context().Err() != nil || strings.Contains(err.Error(), "deadline") {
			t.Errorf("%s socket stayed open: %v", name, err)
		}
	}
}

func TestLogoutEndsTheSessionOnTheServer(t *testing.T) {
	e := setup(t)
	c := e.join("a@example.com", false)
	u, _ := url.Parse(e.url)
	cookies := c.http.Jar.Cookies(u)
	c.want(204, "POST", "/api/logout", map[string]any{}, nil)
	stolen := e.anonymous()
	stolen.http.Jar.SetCookies(u, cookies)
	stolen.want(401, "GET", "/api/me", nil, nil)
}

func TestPagesAndHeaders(t *testing.T) {
	e := setup(t)
	for path, want := range map[string]int{
		"/": 200, "/login": 200, "/b/abc": 200, "/o/token/program": 200, "/assets/a.js": 200, "/healthz": 200, "/readyz": 200,
		"/.env": 404, "/assets/": 404, "/assets/../app.html": 404, "/app.html": 404, "/api/nope": 404, "/wp-login.php": 404,
	} {
		res, err := http.Get(e.url + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s = %d, want %d", path, res.StatusCode, want)
		}
		csp := res.Header.Get("Content-Security-Policy")
		if framable := strings.HasSuffix(csp, "frame-ancestors 'self'"); framable != strings.HasPrefix(path, "/o/") {
			t.Errorf("%s: csp = %q", path, csp)
		}
		// Only the control page connects to OBS.
		if obs := strings.Contains(csp, " ws://127.0.0.1:*"); csp != "" && obs == strings.HasPrefix(path, "/o/") {
			t.Errorf("%s: csp = %q", path, csp)
		}
	}

	req, _ := http.NewRequest("GET", e.url+"/", nil)
	req.Host = "evil.example"
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 421 {
		t.Errorf("wrong host = %d", res.StatusCode)
	}
}

func TestPublicURLMustBeSecure(t *testing.T) {
	for raw, good := range map[string]bool{
		"https://scorebug.example.com": true, "http://localhost:8080": true, "https://x.example/": true,
		"http://scorebug.example.com": false, "http://127.0.0.1:8080": false, "": false, "scorebug.example.com": false, "https://x.example/path": false,
	} {
		if _, err := ParsePublicURL(raw); (err == nil) != good {
			t.Errorf("%q: %v", raw, err)
		}
	}
}
