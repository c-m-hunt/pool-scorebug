# Pool Scorebug

Live score overlays for pool streams, used as OBS browser sources. Multi-user and
public on the internet at https://scorebug.chris-hunt.net. See `README.md` for
use, deployment and the security table.

## Architecture

One container: a Go server that also serves the built React client.

- **`server/`**: Go standard library HTTP, SQLite (`modernc.org/sqlite`, no cgo),
  `coder/websocket`, `go-webauthn`.
  - `internal/match`: the rules. `State` is stored, `Op` changes it, `View` is sent
    to clients with all derived values (scores, winner, who breaks). No I/O.
  - `internal/store`: SQLite. All access checks for boards are in its queries.
  - `internal/auth`: password hashing, tokens, login throttle.
  - `internal/web`: routes, sessions, passkeys, live updates, security headers.
  - `main.go`: `serve`, and the operator commands `invite`, `reset`, `backup`.
- **`client/`**: React, TypeScript, Vite. Two separate pages:
  - `app.html` / `src/app`: the control app, designed for a phone first.
  - `src/obs`: makes the OBS scenes through obs-websocket, from the browser to the
    person's own computer. The server has no part in it. It must never delete or
    move anything in OBS. Port 4455 on a development machine can be a real OBS
    with a real stream, so test on another port.
  - `overlay.html` / `src/overlay`: the overlays. No sign-in, read-only.
- **Kubernetes manifests** are in the `server-setup` repo, in
  `tf/modules/sites/pool-scorebug`. A push to `main` there applies at once.

## Rules to keep

- Clients send an `Op`, never a whole state, so that two scorers cannot overwrite
  each other. Each change increases `rev`, and clients ignore an older `rev`.
- A score is always derived from `Game.Frames`. Do not store a score beside it.
- Put derived values in `View`, not in the client.
- `client/src/types.ts` and `server/internal/match` are kept in step by hand. A new
  layer also goes in `Layers` (Go), `layers` (TS), `overlay/layers.tsx` and
  `OverlaysTab.tsx`.
- Register a route with `user(...)` or `admin(...)` in `web/server.go` unless it
  must be public, and add it to `TestEverythingPrivateNeedsASession`.
- A change that removes access must also close sockets, through `hub`.
- The content security policy allows nothing inline and no other origin, except
  that the control page can open a WebSocket to `127.0.0.1` for OBS. Fonts are
  bundled. React `style` props are fine.
- Never log a path or a token. Log `r.Pattern`.
- The app is one replica: the hub, the throttle and passkey challenges are in memory.

## Overlay styles

Overlays are drawn for 1920 × 1080, where `1rem` = 16px, and scale with the width
of the source. Use `rem` only. Colours come from the theme variables on `.stage`.
The page background must stay transparent.
Panels are see-through (`--solid` in `overlay.css`), except the holding screen. Do not
put one panel on another, because the two colours mix.

## Checks

```bash
cd server && go vet ./... && go test -race ./...
cd client && yarn lint && yarn test && yarn build
```

Formatter: Biome (`yarn format` in `client/`), with tabs.
