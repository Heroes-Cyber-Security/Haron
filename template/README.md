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

In `config.yaml`, `time_travel.skips` and `time_travel.rewinds` accept durations
such as `5m` and block counts such as `1block`, `2blocks`, or `2b`. A block skip
mines that many blocks, up to 100,000 per selection. A block rewind removes that
many blocks, stopping at the challenge's setup block. `time_travel.fastforward`
multipliers such as `2x` shorten the wait between blocks on interval-mined chains.

### Instance context in event hooks

`on_new_block`, `on_tx`, and `on_incoming_tx` can declare a keyword-only
`instance` parameter. Each hook still accepts zero positional arguments,
`chain_id`, or `chain_id` and the event payload.

```python
def on_new_block(chain_id, block, *, instance):
    endpoint = instance.rpc_for(chain_id)
    setup_address = instance.setup_address_for(chain_id)
    if setup_address:
        generate_traffic(endpoint, setup_address, block["number"])
```

The hooks receive the same instance details as `is_solved(instance)`, including
the player address and challenge directory. On multichain challenges, use
`setup_address_for(chain_id)` to select the setup contract for the event's chain.
It returns `None` if the deployment reported no setup address for that chain.

### What the harness funds

The worker funds one account per instance, the deployer, and it funds nothing
else. `DEPLOYER_BALANCE_ETH` in `infra/worker/src/app.py` sets that amount to
10000 ETH. The deployer pays for the deployment of the challenge contracts and
for every ETH the challenge later hands to the player.

The player wallet starts at zero on every chain. A challenge that wants the
player to hold ETH for gas or as puzzle material funds the player inside
`start()`, typically by sending from the deployer with the bundled
`fund_account` helper.

Treat `is_solved` as a check on state the challenge controls. A bare player
balance check only means something when the challenge set that balance itself.
A contract balance is usually the honest condition, because the only way to
move it is the bug the player has to find.

The instance environment exports `PLAYER_ADDRESS` for the player wallet.
`SETUP_ADDRESS` carries the same value for challenges written against the older
name and is deprecated.

## Notes

The example challenge is already solved. It exists to prove a deployment works
end to end, not to be interesting.

The images are the published `hanzlearn/haron` tags. To pin a release, replace
the tags in `docker-compose.yml` with `hanzlearn/haron:<service>-<version>`.
