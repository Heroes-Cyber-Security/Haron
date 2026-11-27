# Haron template

A working Haron deployment in one folder. Copy it anywhere and run it.

## Run

```bash
docker compose up -d
```

Then open `http://localhost:57254` in a browser. Press Start, then press Flag.

The first start is slow. The worker builds the challenge's Python environment
and forge compiles the contracts. Later instances reuse the cached environment.

## How loginless works

`CTF_PLATFORM=loginless` is set on the manager in `docker-compose.yml`. There is
no CTF platform to call and no access token to paste.

On first load the webui generates a UUID session id and keeps it in
`localStorage` under `haron.sessionId`. Every request sends it as the `Token`
header. The manager accepts it as the player identity, keys the instance by it,
and derives the flag from it.

A session belongs to one browser profile. Clearing site data, using a private
window, or opening the site from another browser starts a fresh session. A fresh
session means a fresh instance and a fresh flag.

Rate limiting is per client IP in this mode. Rotating the session id does not
buy a new budget.

## Ports and the public RPC host

Only the webui publishes a port (57254). Its nginx config proxies `/api` to the
manager and `/anvil` plus `/eth` to the forwarder. Nothing else needs to be
reachable from outside.

`RPC_PUBLIC_HOST` controls the RPC URL the manager hands to players. It defaults
to `localhost:57254`. Point it at the host players actually reach when you deploy
somewhere else.

```bash
RPC_PUBLIC_HOST=ctf.example.com docker compose up -d
```

## Adding a challenge

Add a directory under `challenges/`. The directory name is the challenge id the
webui shows.

```text
challenges/
  my-challenge/
    config.yaml
    README.md
    chal.py
    requirements.txt
    foundry.toml
    src/
    my-challenge.zip
```

`README.md` becomes the challenge description in the webui. `config.yaml` holds
the flag template. `<directory name>.zip` is the package the manager uploads to
the worker. The `build.sh` in the example challenge shows how it is built.

Restart the manager after adding a challenge.

```bash
docker compose restart manager
```

## Notes

The example challenge is already solved. It exists to prove a deployment works
end to end, not to be interesting.

The images are the published `hanzlearn/haron` tags. To pin a release, replace
the tags in `docker-compose.yml` with `hanzlearn/haron:<service>-<version>`.
