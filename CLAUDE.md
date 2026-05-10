# Pool Scorebug

Live scorebug/scoreboard for pool matches, designed to be used as an OBS browser source overlay.

## Architecture

Two-part app, packaged as a single Docker image:

- **`server/`** — Go (Gin + Gorilla WebSocket). Serves the built React client and exposes the match state API + WebSocket.
- **`client/`** — React + TypeScript (CRA), Bootstrap 5 / react-bootstrap. Provides the admin UI plus three OBS-friendly overlay views.
- **`state/state.json`** — Persisted match state (mounted as a volume in `docker-compose.yaml`).
- **`obs_config/Pool_Stream.json`** — Sample OBS scene collection that consumes the overlays.

## Routes

Server (`server/server/main.go`):
- `GET  /match` — current scorebug state
- `POST /match` — replace scorebug state (validates, saves, broadcasts over WS)
- `POST /match/:liveGame` — set the live game by index
- `GET  /reset` — reset state
- `GET  /ws` — WebSocket; pushes `{type: "scorebug", data: ...}` on every change

Client routes (all served from the same React bundle):
- `/admin` — edit match, games, config; toggle which game is live
- `/scorebug` — slim bottom bar with team score and live game (transparent background, for OBS overlay)
- `/scoreboard` — full centered scoreboard listing all games
- `/sidebar` — left/right column listing all games, live game highlighted

## Data shape

`Scorebug` = `{ match, config, games[] }` — see `client/src/types.ts` and `server/api/match.go` (kept in sync manually). `Game.homeColour` is `"red" | "yellow" | ""` and drives the colour stripe on the live row; the away player is implicitly the other colour (see `client/src/utils.ts`).

## Live updates

`client/src/services/liveService.ts` opens a WebSocket to `ws://localhost:8080/ws` on mount and patches local state from incoming `scorebug` messages. The admin uses `services/api.ts` for HTTP writes; the overlays are read-only via WS.

## Styling

- Bootstrap is imported globally in `client/src/index.tsx`.
- Per-view CSS lives next to each component:
  - `App.css` — `/scorebug` bottom bar
  - `components/Sidebar/Sidebar.css` — `/sidebar`
  - `components/Scoreboard/Scoreboard.css` — `/scoreboard`
  - `components/Admin/Admin.css` — admin tweaks
- Overlays expect a transparent page background (`index.css` sets `body { background: transparent }`) so OBS can composite them over the video.

## Run

```bash
docker-compose build
docker-compose up -d
# admin       http://localhost:8080/admin
# scorebug    http://localhost:8080/scorebug
# scoreboard  http://localhost:8080/scoreboard
# sidebar     http://localhost:8080/sidebar
```

Local dev (without Docker): `cd client && yarn start` for the React dev server, and `cd server && go run . start ../client/build ../state/state.json` for the API. Note the dev client still hard-codes the WS URL to `localhost:8080`.

## Conventions

- Formatter: Biome (`yarn biome` in `client/`). Tabs for indentation in TS/TSX.
- Keep `server/api/match.go` structs and `client/src/types.ts` in sync when adding fields.
