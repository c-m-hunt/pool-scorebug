// Package store keeps users, sessions and boards in SQLite.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/c-m-hunt/pool-scorebug/server/internal/auth"
	"github.com/c-m-hunt/pool-scorebug/server/internal/match"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
)

const (
	sessionLife = 30 * 24 * time.Hour
	sessionIdle = 14 * 24 * time.Hour
	inviteLife  = 7 * 24 * time.Hour
	resetLife   = 24 * time.Hour
	keepResults = 200
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	email TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	admin INTEGER NOT NULL DEFAULT 0,
	disabled INTEGER NOT NULL DEFAULT 0,
	password_hash TEXT NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS sessions (
	hash TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	seen_at INTEGER NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);
-- An invite with a user_id resets that user's password; without one it makes a
-- new account.
CREATE TABLE IF NOT EXISTS invites (
	hash TEXT PRIMARY KEY,
	email TEXT NOT NULL,
	admin INTEGER NOT NULL DEFAULT 0,
	user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS passkeys (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	credential TEXT NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS boards (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	owner_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	overlay_token TEXT NOT NULL UNIQUE,
	state TEXT NOT NULL,
	rev INTEGER NOT NULL DEFAULT 1,
	updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS boards_owner ON boards(owner_id);
CREATE TABLE IF NOT EXISTS scorers (
	board_id TEXT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	PRIMARY KEY (board_id, user_id)
) STRICT;
CREATE TABLE IF NOT EXISTS results (
	id INTEGER PRIMARY KEY,
	board_id TEXT NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
	ended_at INTEGER NOT NULL,
	view TEXT NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS results_board ON results(board_id, ended_at);
`

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	q := url.Values{"_txlock": {"immediate"}, "_pragma": {
		"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)",
	}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// One connection: SQLite has one writer anyway, and this makes every
	// read-change-write below safe without more locking.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &Store{db}, nil
}

func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Backup writes a consistent copy of the database to a new file.
func (s *Store) Backup(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// one turns "no rows" and "nothing changed" into ErrNotFound.
func one(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

func found(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func collect[T any](rows *sql.Rows, err error, scan func(*sql.Rows, *T) error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func NormaliseEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// ---- Users ---------------------------------------------------------------

type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Admin        bool   `json:"admin"`
	Disabled     bool   `json:"disabled"`
	PasswordHash string `json:"-"`
}

const userColumns = "u.id, u.email, u.name, u.admin, u.disabled, u.password_hash"

func (u *User) fields() []any {
	return []any{&u.ID, &u.Email, &u.Name, &u.Admin, &u.Disabled, &u.PasswordHash}
}

func (s *Store) userWhere(ctx context.Context, where string, arg any) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users u WHERE "+where, arg).Scan(u.fields()...)
	return u, found(err)
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return s.userWhere(ctx, "u.email = ?", NormaliseEmail(email))
}

func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	return s.userWhere(ctx, "u.id = ?", id)
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users u ORDER BY u.name, u.email")
	return collect(rows, err, func(r *sql.Rows, u *User) error { return r.Scan(u.fields()...) })
}

// SetDisabled also ends the user's sessions, so that it takes effect at once.
func (s *Store) SetDisabled(ctx context.Context, id string, disabled bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, "UPDATE users SET disabled = ? WHERE id = ?", disabled, id)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", id)
		return err
	})
}

// SetPassword changes the password and ends every session except keepToken's.
func (s *Store) SetPassword(ctx context.Context, userID, hash, keepToken string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", hash, userID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND hash != ?", userID, auth.HashToken(keepToken))
		return err
	})
}

// ---- Invites and password resets -----------------------------------------

type Invite struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Admin     bool   `json:"admin"`
	Reset     bool   `json:"reset"`
	ExpiresAt int64  `json:"expiresAt"`
}

// CreateInvite returns the secret token. Only its hash is stored.
func (s *Store) CreateInvite(ctx context.Context, email string, admin bool, now time.Time) (string, error) {
	email = NormaliseEmail(email)
	token := auth.NewToken()
	return token, s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE email = ?", email).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrExists
		}
		return replaceInvite(ctx, tx, email, admin, nil, token, now.Add(inviteLife))
	})
}

func (s *Store) CreateReset(ctx context.Context, u User, now time.Time) (string, error) {
	token := auth.NewToken()
	return token, s.tx(ctx, func(tx *sql.Tx) error {
		return replaceInvite(ctx, tx, u.Email, u.Admin, u.ID, token, now.Add(resetLife))
	})
}

// replaceInvite keeps one live link per address: a new link cancels the old one.
func replaceInvite(ctx context.Context, tx *sql.Tx, email string, admin bool, userID any, token string, expires time.Time) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM invites WHERE email = ?", email); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO invites (hash, email, admin, user_id, expires_at) VALUES (?, ?, ?, ?, ?)",
		auth.HashToken(token), email, admin, userID, expires.UnixMilli())
	return err
}

const inviteColumns = "hash, email, admin, user_id IS NOT NULL, expires_at"

func (i *Invite) fields() []any { return []any{&i.ID, &i.Email, &i.Admin, &i.Reset, &i.ExpiresAt} }

func (s *Store) Invites(ctx context.Context, now time.Time) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+inviteColumns+" FROM invites WHERE expires_at > ? ORDER BY expires_at DESC", now.UnixMilli())
	return collect(rows, err, func(r *sql.Rows, i *Invite) error { return r.Scan(i.fields()...) })
}

func (s *Store) InviteByToken(ctx context.Context, token string, now time.Time) (Invite, error) {
	var i Invite
	err := s.db.QueryRowContext(ctx, "SELECT "+inviteColumns+" FROM invites WHERE hash = ? AND expires_at > ?",
		auth.HashToken(token), now.UnixMilli()).Scan(i.fields()...)
	return i, found(err)
}

func (s *Store) DeleteInvite(ctx context.Context, id string) error {
	return one(s.db.ExecContext(ctx, "DELETE FROM invites WHERE hash = ?", id))
}

// UseInvite spends the token and sets the password, in one step so that a link
// works once. A reset also removes passkeys and sessions: it is the recovery
// path for a stolen account, so nothing the thief added can survive it.
func (s *Store) UseInvite(ctx context.Context, token, name, passwordHash string, now time.Time) (User, error) {
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var email string
		var admin bool
		var userID sql.NullString
		err := tx.QueryRowContext(ctx, "DELETE FROM invites WHERE hash = ? AND expires_at > ? RETURNING email, admin, user_id",
			auth.HashToken(token), now.UnixMilli()).Scan(&email, &admin, &userID)
		if err != nil {
			return found(err)
		}
		if userID.Valid {
			id = userID.String
			for _, q := range []string{"DELETE FROM sessions WHERE user_id = ?", "DELETE FROM passkeys WHERE user_id = ?"} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
			return one(tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, id))
		}
		id = rand.Text()
		_, err = tx.ExecContext(ctx, "INSERT INTO users (id, email, name, admin, password_hash, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			id, email, name, admin, passwordHash, now.UnixMilli())
		return err
	})
	if err != nil {
		return User{}, err
	}
	return s.UserByID(ctx, id)
}

// ---- Sessions ------------------------------------------------------------

func (s *Store) CreateSession(ctx context.Context, userID string, now time.Time) (string, error) {
	token := auth.NewToken()
	ms := now.UnixMilli()
	// Signing in is rare, so it is also when old rows are cleared out.
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE created_at < ? OR seen_at < ?",
		now.Add(-sessionLife).UnixMilli(), now.Add(-sessionIdle).UnixMilli()); err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM invites WHERE expires_at < ?", ms); err != nil {
		return "", err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions (hash, user_id, created_at, seen_at) VALUES (?, ?, ?, ?)",
		auth.HashToken(token), userID, ms, ms)
	return token, err
}

func (s *Store) UserBySession(ctx context.Context, token string, now time.Time) (User, error) {
	var u User
	var seen int64
	hash := auth.HashToken(token)
	err := s.db.QueryRowContext(ctx, "SELECT "+userColumns+`, s.seen_at FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.hash = ? AND u.disabled = 0 AND s.created_at > ? AND s.seen_at > ?`,
		hash, now.Add(-sessionLife).UnixMilli(), now.Add(-sessionIdle).UnixMilli()).Scan(append(u.fields(), &seen)...)
	if err != nil {
		return u, found(err)
	}
	// Once an hour is accurate enough, and saves a disk write for each request.
	if now.UnixMilli()-seen > time.Hour.Milliseconds() {
		_, err = s.db.ExecContext(ctx, "UPDATE sessions SET seen_at = ? WHERE hash = ?", now.UnixMilli(), hash)
	}
	return u, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE hash = ?", auth.HashToken(token))
	return err
}

// ---- Passkeys ------------------------------------------------------------

type Passkey struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"createdAt"`
	Credential []byte `json:"-"`
}

func (s *Store) Passkeys(ctx context.Context, userID string) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, created_at, credential FROM passkeys WHERE user_id = ? ORDER BY created_at", userID)
	return collect(rows, err, func(r *sql.Rows, p *Passkey) error {
		return r.Scan(&p.ID, &p.Name, &p.CreatedAt, &p.Credential)
	})
}

func (s *Store) AddPasskey(ctx context.Context, userID string, p Passkey) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO passkeys (id, user_id, name, credential, created_at) VALUES (?, ?, ?, ?, ?)",
		p.ID, userID, p.Name, string(p.Credential), p.CreatedAt)
	return err
}

func (s *Store) UpdatePasskey(ctx context.Context, id string, credential []byte) error {
	return one(s.db.ExecContext(ctx, "UPDATE passkeys SET credential = ? WHERE id = ?", string(credential), id))
}

func (s *Store) DeletePasskey(ctx context.Context, userID, id string) error {
	return one(s.db.ExecContext(ctx, "DELETE FROM passkeys WHERE id = ? AND user_id = ?", id, userID))
}

// ---- Boards --------------------------------------------------------------

type Board struct {
	ID           string
	Name         string
	OwnerID      string
	OwnerName    string
	OverlayToken string
	Rev          int64
	UpdatedAt    int64
	State        match.State
}

const boardSelect = `SELECT b.id, b.name, b.owner_id, o.name, b.overlay_token, b.rev, b.updated_at, b.state
	FROM boards b JOIN users o ON o.id = b.owner_id `

// visibleTo limits a query to boards a user owns or scores. Every query made
// for a signed-in user goes through it, so a board that is not yours and a
// board that does not exist look the same.
const visibleTo = `(b.owner_id = ? OR EXISTS (SELECT 1 FROM scorers c WHERE c.board_id = b.id AND c.user_id = ?))`

func scanBoard(scan func(...any) error, b *Board) error {
	var state []byte
	if err := scan(&b.ID, &b.Name, &b.OwnerID, &b.OwnerName, &b.OverlayToken, &b.Rev, &b.UpdatedAt, &state); err != nil {
		return found(err)
	}
	return json.Unmarshal(state, &b.State)
}

func (s *Store) Boards(ctx context.Context, userID string) ([]Board, error) {
	rows, err := s.db.QueryContext(ctx, boardSelect+"WHERE "+visibleTo+" ORDER BY b.updated_at DESC", userID, userID)
	return collect(rows, err, func(r *sql.Rows, b *Board) error { return scanBoard(r.Scan, b) })
}

func (s *Store) Board(ctx context.Context, userID, id string) (Board, error) {
	var b Board
	row := s.db.QueryRowContext(ctx, boardSelect+"WHERE b.id = ? AND "+visibleTo, id, userID, userID)
	return b, scanBoard(row.Scan, &b)
}

// BoardByToken is for overlays, which have no user. An overlay stops when the
// owner's account is disabled.
func (s *Store) BoardByToken(ctx context.Context, token string) (Board, error) {
	var b Board
	row := s.db.QueryRowContext(ctx, boardSelect+"WHERE b.overlay_token = ? AND o.disabled = 0", token)
	return b, scanBoard(row.Scan, &b)
}

// CreateBoard returns ErrExists when the owner already has limit boards.
func (s *Store) CreateBoard(ctx context.Context, ownerID, name string, limit int, now time.Time) (string, error) {
	id := rand.Text()
	state, err := json.Marshal(match.New())
	if err != nil {
		return "", err
	}
	return id, s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM boards WHERE owner_id = ?", ownerID).Scan(&n); err != nil {
			return err
		}
		if n >= limit {
			return ErrExists
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO boards (id, name, owner_id, overlay_token, state, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			id, name, ownerID, auth.NewToken(), string(state), now.UnixMilli())
		return err
	})
}

// UpdateBoard applies op and returns the board as it is after the change.
func (s *Store) UpdateBoard(ctx context.Context, userID, id string, op match.Op, now time.Time) (Board, error) {
	var b Board
	err := s.tx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, boardSelect+"WHERE b.id = ? AND "+visibleTo, id, userID, userID)
		if err := scanBoard(row.Scan, &b); err != nil {
			return err
		}
		before := b.State
		after, err := match.Apply(before, op, now)
		if err != nil {
			return err
		}
		if op.Type == "newMatch" && before.Started() {
			if err := saveResult(ctx, tx, id, before.View(), now); err != nil {
				return err
			}
		}
		state, err := json.Marshal(after)
		if err != nil {
			return err
		}
		b.State, b.Rev, b.UpdatedAt = after, b.Rev+1, now.UnixMilli()
		_, err = tx.ExecContext(ctx, "UPDATE boards SET state = ?, rev = ?, updated_at = ? WHERE id = ?", string(state), b.Rev, b.UpdatedAt, id)
		return err
	})
	return b, err
}

func saveResult(ctx context.Context, tx *sql.Tx, boardID string, v match.View, now time.Time) error {
	view, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO results (board_id, ended_at, view) VALUES (?, ?, ?)", boardID, now.UnixMilli(), string(view)); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM results WHERE board_id = ? AND id NOT IN
		(SELECT id FROM results WHERE board_id = ? ORDER BY id DESC LIMIT ?)`, boardID, boardID, keepResults)
	return err
}

type Result struct {
	ID      int64      `json:"id"`
	EndedAt int64      `json:"endedAt"`
	View    match.View `json:"view"`
}

func (s *Store) Results(ctx context.Context, userID, boardID string) ([]Result, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.ended_at, r.view FROM results r JOIN boards b ON b.id = r.board_id
		WHERE b.id = ? AND `+visibleTo+" ORDER BY r.id DESC LIMIT 50", boardID, userID, userID)
	return collect(rows, err, func(r *sql.Rows, v *Result) error {
		var view []byte
		if err := r.Scan(&v.ID, &v.EndedAt, &view); err != nil {
			return err
		}
		return json.Unmarshal(view, &v.View)
	})
}

// The changes below are for the owner only.

func (s *Store) RenameBoard(ctx context.Context, ownerID, id, name string) error {
	return one(s.db.ExecContext(ctx, "UPDATE boards SET name = ? WHERE id = ? AND owner_id = ?", name, id, ownerID))
}

func (s *Store) DeleteBoard(ctx context.Context, ownerID, id string) error {
	return one(s.db.ExecContext(ctx, "DELETE FROM boards WHERE id = ? AND owner_id = ?", id, ownerID))
}

func (s *Store) RotateOverlayToken(ctx context.Context, ownerID, id string) error {
	return one(s.db.ExecContext(ctx, "UPDATE boards SET overlay_token = ? WHERE id = ? AND owner_id = ?", auth.NewToken(), id, ownerID))
}

type Scorer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (s *Store) Scorers(ctx context.Context, boardID string) ([]Scorer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.name, u.email FROM scorers c JOIN users u ON u.id = c.user_id
		WHERE c.board_id = ? ORDER BY u.name`, boardID)
	return collect(rows, err, func(r *sql.Rows, v *Scorer) error { return r.Scan(&v.ID, &v.Name, &v.Email) })
}

func (s *Store) AddScorer(ctx context.Context, ownerID, boardID, email string) error {
	return one(s.db.ExecContext(ctx, `INSERT OR REPLACE INTO scorers (board_id, user_id)
		SELECT b.id, u.id FROM boards b, users u
		WHERE b.id = ? AND b.owner_id = ? AND u.email = ? AND u.disabled = 0 AND u.id != b.owner_id`,
		boardID, ownerID, NormaliseEmail(email)))
}

// RemoveScorer lets an owner remove anybody, and a scorer remove themself.
func (s *Store) RemoveScorer(ctx context.Context, actorID, boardID, userID string) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM scorers WHERE board_id = ? AND user_id = ?
		AND (user_id = ? OR EXISTS (SELECT 1 FROM boards b WHERE b.id = scorers.board_id AND b.owner_id = ?))`,
		boardID, userID, actorID, actorID))
}
