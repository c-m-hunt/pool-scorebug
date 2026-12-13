// Command scorebug serves the pool scorebug app, and has the few operator
// commands that must work when nobody can sign in.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/c-m-hunt/pool-scorebug/server/internal/store"
	"github.com/c-m-hunt/pool-scorebug/server/internal/web"
)

const usage = `Usage: scorebug <command>

  serve                      run the server
  invite [-admin] <email>    print a link that creates an account
  reset <email>              print a link that sets a new password
  backup                     write a copy of the database to stdout

Environment:
  PUBLIC_URL   the origin people use, e.g. https://scorebug.example.com
  DATA_DIR     where the database is kept       (default /data)
  STATIC_DIR   where the built client is        (default /app/client)
  ADDR         the address to listen on         (default :8080)
`

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "scorebug:", err)
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("no command given")
	}
	publicURL, err := web.ParsePublicURL(os.Getenv("PUBLIC_URL"))
	if err != nil {
		return err
	}
	dataDir := env("DATA_DIR", "/data")
	st, err := store.Open(filepath.Join(dataDir, "scorebug.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch command, args := args[0], args[1:]; command {
	case "serve":
		srv, err := web.New(st, publicURL, env("STATIC_DIR", "/app/client"))
		if err != nil {
			return err
		}
		return serve(ctx, srv, env("ADDR", ":8080"))

	case "invite":
		flags := flag.NewFlagSet("invite", flag.ContinueOnError)
		admin := flags.Bool("admin", false, "make the account an administrator")
		if err := flags.Parse(args); err != nil {
			return err
		}
		email := store.NormaliseEmail(flags.Arg(0))
		if !web.ValidEmail(email) {
			return errors.New("give one valid email address")
		}
		token, err := st.CreateInvite(ctx, email, *admin, time.Now())
		if errors.Is(err, store.ErrExists) {
			return errors.New("that account exists already; use reset")
		}
		if err != nil {
			return err
		}
		fmt.Println(web.InviteURL(publicURL, token))

	case "reset":
		if len(args) != 1 {
			return errors.New("give one email address")
		}
		u, err := st.UserByEmail(ctx, args[0])
		if err != nil {
			return err
		}
		token, err := st.CreateReset(ctx, u, time.Now())
		if err != nil {
			return err
		}
		fmt.Println(web.InviteURL(publicURL, token))

	case "backup":
		return backup(ctx, st, dataDir)

	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", command)
	}
	return nil
}

func backup(ctx context.Context, st *store.Store, dataDir string) error {
	dir, err := os.MkdirTemp(dataDir, "backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "scorebug.db")
	if err := st.Backup(ctx, path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(os.Stdout, f)
	return err
}

func serve(ctx context.Context, srv *web.Server, addr string) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("listening", "addr", addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("stopping")
	srv.Close()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}
