# Pool Scorebug

Live score overlays for pool streams. Score a match on a phone beside the table,
and the overlays in OBS change at once, anywhere on the internet.

## How it works

- A **board** holds one match at a time and has one set of secret overlay links.
  Set the links up in OBS once, then use the same board for each match.
- The owner of a board can add **scorers**. Two people can score at the same time.
- Accounts are **by invitation**. An administrator makes a link for each person.

## Overlays

**Set up OBS** on the Overlays tab makes all the scenes. Use it in Chrome, Edge or
Firefox on the computer that runs OBS 28 or later, with the WebSocket server on
(**Tools → WebSocket Server Settings**). It adds scenes with names that start with
`Pool:` and deletes nothing. Add your camera to the scene `Pool: Camera`, and it
shows in the others. Run it again to point the same scenes to another board or to
new links.

To do it by hand, add a browser source of **1920 × 1080** and use the **Program**
link from the same tab. The switches on that tab then control what the stream shows.
A full-frame overlay hides the small ones while it is on.

| Layer | Shows |
| --- | --- |
| `scorebug` | Bar at the bottom: team score, live game, ball colours. A cue ball marks who breaks |
| `corner` | Small score box in the corner |
| `race` | Frames won by each player, against the target |
| `clock` | Shot clock |
| `lowerthird` | Caption for a name or a message |
| `ticker` | Text that scrolls across the bottom |
| `sidebar` | All games, in a column at the side |
| `scoreboard` | All games, full frame |
| `versus` | Intro for the two players of the live game, full frame |
| `result` | Who won or who leads, full frame |
| `holding` | Screen for before and after the match, with a countdown |

Each layer also has its own link, `/o/<token>/<layer>`, which is always visible.
Use these to control the overlays with OBS scenes. Add `?side=left` or
`?side=right` to move a layer that sits at an edge. There are three themes:
Pulse (black and white), Chalk (light) and Baize (green).

`obs_config/Pool_Stream.json` is a sample scene collection. Replace
`YOUR-OVERLAY-TOKEN` in it with the token from your link.

## Run it locally

```bash
docker compose up -d --build
docker compose exec scorebug /scorebug invite -admin you@example.com
```

Open the link that the second command prints. The app is at
http://localhost:8091. Use `localhost` and not `127.0.0.1`.

### Development

```bash
cd client && yarn install && yarn dev
```

```bash
cd server && PUBLIC_URL=http://localhost:5173 DATA_DIR=. go run . serve
```

Open http://localhost:5173. Tests: `go test -race ./...` in `server/`, and
`yarn lint && yarn test && yarn build` in `client/`.

## Deploy

The app runs on the `do-lon1-ch` cluster at https://scorebug.chris-hunt.net. The
manifests are in the `server-setup` repo, in `tf/modules/sites/pool-scorebug`.
Spacelift applies them on each push to `main` of that repo. A push to `main` of
this repo builds an image, tests it, and changes the image digest there.

### First deploy

Do these in order. The Deployment needs an image that exists, so the first image
is pushed by hand.

1. Make the image repository:

   ```bash
   aws ecr create-repository --profile personal --region eu-west-1 --repository-name sites/pool-scorebug --image-scanning-configuration scanOnPush=true
   ```

2. Sign Docker in to ECR, then build and push a `linux/amd64` image with the tag
   `latest` to that repository.
3. Merge the `feat/pool-scorebug` branch of `server-setup` to `main`.
4. In this GitHub repo, set two Actions secrets: `AWS_DEPLOY_ROLE_ARN` (the
   Terraform output `pool_scorebug_github_actions_role_arn`) and
   `SERVER_REPO_DEPLOY_KEY` (a deploy key with write access to `server-setup`).
5. Make the first administrator:

   ```bash
   kubectl --context do-lon1-ch exec -n sites deploy/pool-scorebug -- /scorebug invite -admin you@example.com
   ```

DNS for `*.chris-hunt.net` already points to the cluster.

### Operate

An administrator cannot sign in. This prints a link that sets a new password:

```bash
kubectl --context do-lon1-ch exec -n sites deploy/pool-scorebug -- /scorebug reset you@example.com
```

Back up the database. Do this before a risky change, and keep the file private:

```bash
kubectl --context do-lon1-ch exec -n sites deploy/pool-scorebug -- /scorebug backup > scorebug-backup.db
```

## Security

| Risk | Control |
| --- | --- |
| Stolen database | Passwords use Argon2id. Session and invite tokens are stored only as hashes. Overlay tokens are stored as they are, because the owner must be able to copy them, and they give read access only |
| Password guessing | After 5 wrong attempts an account must wait, up to 5 minutes. Unknown accounts get the same answers. The limit is for each account and not for each address, because the cluster cannot see client addresses |
| Account locked by an attacker | Passkey sign-in and open sessions are not affected by the limit |
| Stolen session | The cookie is `HttpOnly`, `Secure`, `SameSite=Strict` and `__Host-`. A password change or a new passkey needs the current password. Sessions end after 14 days without use, or 30 days |
| Stolen account | A reset link ends all sessions and removes all passkeys |
| Requests from other sites | `Sec-Fetch-Site` and `Origin` checks on each change and each WebSocket. Unknown host names are refused |
| Script injection | React escapes all text. The content security policy allows only files from this origin, and nothing inline |
| Leaked overlay link | It is read-only. The owner can replace it, and the old link stops at once |
| Access to another user's board | Each query is limited to boards that the user owns or scores. Others return 404 |
| Container break-out | Distroless image, non-root, read-only disk, no capabilities, and a network policy that allows no outgoing connections |

Known limits:

- A person with an overlay link can see that board until the owner replaces it.
- The path of an overlay link, with its token, is in the ingress access log.
- There is one replica. A deploy stops the app for a few seconds. Overlays keep
  the last score and reconnect by themselves.
- There is no flood protection in front of the cluster.
