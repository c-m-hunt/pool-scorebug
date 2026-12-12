package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/c-m-hunt/pool-scorebug/server/internal/match"
	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
)

const (
	maxPerBoard = 100
	maxSockets  = 2000
	// Shorter than the 60 second idle timeout of the ingress.
	pingEvery = 25 * time.Second

	// statusGone tells the client that the link or the access is not valid, so
	// that it waits a long time before it tries again.
	statusGone = websocket.StatusCode(4404)
)

// hub sends board changes to the sockets that watch them.
type hub struct {
	mu     sync.Mutex
	boards map[string]map[*subscriber]struct{}
	total  int
}

type subscriber struct {
	userID string // empty for an overlay
	cancel context.CancelFunc
	// latest holds one message. Each message is the whole state, so a slow
	// client skips to the newest one and never builds up a queue.
	latest chan []byte
}

func newHub() *hub { return &hub{boards: map[string]map[*subscriber]struct{}{}} }

func (h *hub) add(boardID string, sub *subscriber) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total >= maxSockets || len(h.boards[boardID]) >= maxPerBoard {
		return false
	}
	if h.boards[boardID] == nil {
		h.boards[boardID] = map[*subscriber]struct{}{}
	}
	h.boards[boardID][sub] = struct{}{}
	h.total++
	return true
}

func (h *hub) remove(boardID string, sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, found := h.boards[boardID][sub]; found {
		h.total--
		delete(h.boards[boardID], sub)
	}
	if len(h.boards[boardID]) == 0 {
		delete(h.boards, boardID)
	}
}

func (h *hub) publish(boardID string, msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.boards[boardID] {
		select {
		case <-sub.latest:
		default:
		}
		// Cannot block: the lock makes this the only sender.
		sub.latest <- msg
	}
}

func (h *hub) closeWhere(match func(boardID string, sub *subscriber) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, subs := range h.boards {
		for sub := range subs {
			if match(id, sub) {
				sub.cancel()
			}
		}
	}
}

func (h *hub) closeBoard(id string) {
	h.closeWhere(func(b string, _ *subscriber) bool { return b == id })
}
func (h *hub) closeUser(id string) {
	h.closeWhere(func(_ string, s *subscriber) bool { return s.userID == id })
}
func (h *hub) closeAll() { h.closeWhere(func(string, *subscriber) bool { return true }) }

// stateMessage is sent for every change. Rev lets a client ignore a message that
// arrives late; now lets it correct its own clock for countdowns.
func stateMessage(b store.Board) []byte {
	msg, err := json.Marshal(struct {
		Rev  int64      `json:"rev"`
		Now  int64      `json:"now"`
		View match.View `json:"view"`
	}{b.Rev, time.Now().UnixMilli(), b.State.View()})
	if err != nil {
		panic(err) // View has only plain types, so this cannot fail.
	}
	return msg
}

func (s *Server) overlayLive(w http.ResponseWriter, r *http.Request) error {
	return s.live(w, r, "", func(ctx context.Context) (store.Board, error) {
		return s.store.BoardByToken(ctx, r.PathValue("token"))
	})
}

func (s *Server) boardLive(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.live(w, r, u.ID, func(ctx context.Context) (store.Board, error) {
		return s.store.Board(ctx, u.ID, r.PathValue("id"))
	})
}

func (s *Server) live(w http.ResponseWriter, r *http.Request, userID string, load func(context.Context) (store.Board, error)) error {
	b, loadErr := load(r.Context())
	if loadErr != nil && !errors.Is(loadErr, store.ErrNotFound) {
		return loadErr
	}

	// Accept checks that the Origin is this host, so another site cannot open a
	// socket with the user's cookie.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil // Accept has written the response.
	}
	defer conn.CloseNow()

	// A browser cannot read the status of a refused upgrade, so a bad link is
	// reported with a close code instead.
	if loadErr != nil {
		conn.Close(statusGone, "not found")
		return nil
	}

	// Clients never send anything. CloseRead handles pings and closes, and drops
	// a client that does send.
	ctx, cancel := context.WithCancel(conn.CloseRead(context.Background()))
	defer cancel()

	sub := &subscriber{userID: userID, cancel: cancel, latest: make(chan []byte, 1)}
	if !s.hub.add(b.ID, sub) {
		conn.Close(websocket.StatusTryAgainLater, "too many connections")
		return nil
	}
	defer s.hub.remove(b.ID, sub)

	// Load again now that changes are being received, so that nothing that
	// happened in between is missed, and so that a link revoked in between is
	// not honoured.
	if b, err = load(ctx); err != nil {
		conn.Close(statusGone, "not found")
		return nil
	}
	if !send(ctx, conn, stateMessage(b)) {
		return nil
	}

	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		select {
		case msg := <-sub.latest:
			if !send(ctx, conn, msg) {
				return nil
			}
		case <-ping.C:
			pingCtx, stop := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pingCtx)
			stop()
			// Page scripts cannot see a WebSocket ping. This message lets the
			// client notice a connection that died without being closed.
			if err != nil || !send(ctx, conn, []byte(`{"heartbeat":true}`)) {
				return nil
			}
		case <-ctx.Done():
			conn.Close(websocket.StatusServiceRestart, "reconnect")
			return nil
		}
	}
}

func send(ctx context.Context, conn *websocket.Conn, msg []byte) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, msg) == nil
}
